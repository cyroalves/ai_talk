package importer

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestParseCreationTime(t *testing.T) {
	quero := time.Date(2026, 7, 2, 20, 16, 5, 0, time.UTC)
	if got, ok := parseCreationTime("2026-07-02T20:16:05.000000Z\n"); !ok || !got.Equal(quero) {
		t.Errorf("got %v ok=%v, quero %v", got, ok, quero)
	}
	for _, s := range []string{"", "lixo", "1904-01-01T00:00:00.000000Z", "1970-01-01T00:00:00Z"} {
		if got, ok := parseCreationTime(s); ok {
			t.Errorf("%q deveria ser rejeitado, got %v", s, got)
		}
	}
}

func TestConverterM4A(t *testing.T) {
	for _, bin := range []string{"ffmpeg", "ffprobe"} {
		if _, err := exec.LookPath(bin); err != nil {
			t.Skipf("%s não instalado", bin)
		}
	}
	dir := t.TempDir()
	// Nome com ":" e espaço, como o usuário pode dar no Gravador.
	m4a := filepath.Join(dir, "Reunião 10:30.m4a")
	if out, err := exec.Command("ffmpeg", "-loglevel", "error", "-f", "lavfi",
		"-i", "sine=duration=1:sample_rate=48000", "-c:a", "aac",
		"-metadata", "creation_time=2026-07-02T20:16:05Z", "file:"+m4a).CombinedOutput(); err != nil {
		t.Fatalf("gerando m4a: %v\n%s", err, out)
	}
	wav := filepath.Join(dir, "saida.wav")
	if err := Converter(m4a, wav); err != nil {
		t.Fatal(err)
	}
	// 1s de 16kHz mono s16 = 32000 bytes + cabeçalho.
	if fi, err := os.Stat(wav); err != nil || fi.Size() < 31000 || fi.Size() > 36000 {
		t.Errorf("WAV com tamanho inesperado: %v %v", fi, err)
	}
	if got, ok := DataGravacao(m4a); !ok || !got.Equal(time.Date(2026, 7, 2, 20, 16, 5, 0, time.UTC)) {
		t.Errorf("DataGravacao = %v ok=%v", got, ok)
	}
}

func TestConverterArquivoInvalido(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg não instalado")
	}
	dir := t.TempDir()
	ruim := filepath.Join(dir, "ruim.m4a")
	os.WriteFile(ruim, []byte("nao sou audio"), 0o644)
	wav := filepath.Join(dir, "saida.wav")
	if err := Converter(ruim, wav); err == nil {
		t.Error("esperava erro")
	}
	if _, err := os.Stat(wav); err == nil {
		t.Error("não deveria sobrar WAV parcial")
	}
}
