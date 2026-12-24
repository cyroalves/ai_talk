// Package importer prepara gravações feitas fora do ata (ex.: Gravador do
// iPhone, .m4a) para o pipeline: converte para o WAV que o Whisper espera e
// descobre quando a gravação foi feita.
package importer

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Converter decodifica qualquer áudio que o ffmpeg leia para WAV 16kHz mono.
// O arquivo de origem nunca é alterado.
func Converter(origem, wav string) error {
	fi, err := os.Stat(origem)
	if err != nil {
		return fmt.Errorf("áudio %q: %w", origem, err)
	}
	if fi.IsDir() {
		return fmt.Errorf("%q é uma pasta, não um arquivo de áudio", origem)
	}
	// -nostdin: o stdin é do ata (menus). -vn: ignora capa/vídeo.
	cmd := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		"-i", url(origem), "-vn", "-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", url(wav))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		os.Remove(wav) // não deixa WAV parcial passar por válido
		return fmt.Errorf("ffmpeg não conseguiu converter %q: %w\n%s",
			origem, err, strings.TrimSpace(stderr.String()))
	}
	return nil
}

// DataGravacao lê o creation_time dos metadados (o Gravador do iPhone grava em
// UTC) e devolve no fuso local. ok=false se o arquivo não traz a informação; a
// data de modificação não serve de fallback, pois costuma ser a do download.
func DataGravacao(origem string) (t time.Time, ok bool) {
	out, err := exec.Command("ffprobe", "-v", "error",
		"-show_entries", "format_tags=creation_time",
		"-of", "default=noprint_wrappers=1:nokey=1", url(origem)).Output()
	if err != nil {
		return time.Time{}, false
	}
	return parseCreationTime(string(out))
}

func parseCreationTime(s string) (time.Time, bool) {
	t, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(s))
	// Relógio zerado aparece como 1904 (época do QuickTime) ou 1970.
	if err != nil || t.Year() <= 1970 {
		return time.Time{}, false
	}
	return t.Local(), true
}

// EhWav diz se o arquivo já é WAV pela extensão.
func EhWav(path string) bool { return strings.EqualFold(filepath.Ext(path), ".wav") }

// url força o protocolo file: — sem isso o ffmpeg lê "10:30.m4a" como protocolo "10".
func url(path string) string { return "file:" + path }
