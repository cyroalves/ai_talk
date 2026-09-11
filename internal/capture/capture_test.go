package capture

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// makeWav gera um WAV mono 16k pcm_s16le com `secs` segundos de senóide.
func makeWav(t *testing.T, path string, secs float64) {
	t.Helper()
	cmd := exec.Command("ffmpeg", "-y", "-loglevel", "error",
		"-f", "lavfi", "-i", fmt.Sprintf("sine=frequency=440:duration=%g", secs),
		"-ac", "1", "-ar", "16000", "-c:a", "pcm_s16le", path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("gerar %s: %v\n%s", path, err, out)
	}
}

func duration(t *testing.T, path string) float64 {
	t.Helper()
	out, err := exec.Command("ffprobe", "-v", "error",
		"-show_entries", "format=duration", "-of", "csv=p=0", path).Output()
	if err != nil {
		t.Fatalf("ffprobe %s: %v", path, err)
	}
	d, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	if err != nil {
		t.Fatalf("parse duração %q: %v", out, err)
	}
	return d
}

func requireFFmpeg(t *testing.T) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg indisponível")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe indisponível")
	}
}

// newRecorderWithSegs monta um Recorder já com segmentos finalizados, pulando a
// captura (que exige hardware de áudio). Exercita Finalize/concat de verdade.
func newRecorderWithSegs(finalOut string, segs []string) *Recorder {
	r := NewRecorder(Options{}, finalOut)
	r.segs = segs
	return r
}

func TestFinalizeConcatSomaDuracoes(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	s1 := filepath.Join(dir, "reuniao.part1.wav")
	s2 := filepath.Join(dir, "reuniao.part2.wav")
	makeWav(t, s1, 3)
	makeWav(t, s2, 2)

	out := filepath.Join(dir, "reuniao.wav")
	rec := newRecorderWithSegs(out, []string{s1, s2})
	if err := rec.Finalize(out); err != nil {
		t.Fatal(err)
	}
	if d := duration(t, out); d < 4.9 || d > 5.1 {
		t.Fatalf("duração concatenada = %.3fs, esperado ~5s", d)
	}
	// os segmentos devem ter sido removidos
	if _, err := os.Stat(s1); !os.IsNotExist(err) {
		t.Errorf("segmento %s não foi removido", s1)
	}
}

func TestFinalizeUmSegmentoRenomeia(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	s1 := filepath.Join(dir, "reuniao.part1.wav")
	makeWav(t, s1, 2)

	out := filepath.Join(dir, "reuniao.wav")
	rec := newRecorderWithSegs(out, []string{s1})
	if err := rec.Finalize(out); err != nil {
		t.Fatal(err)
	}
	if d := duration(t, out); d < 1.9 || d > 2.1 {
		t.Fatalf("duração = %.3fs, esperado ~2s", d)
	}
	if _, err := os.Stat(s1); !os.IsNotExist(err) {
		t.Errorf("segmento %s deveria ter sido renomeado", s1)
	}
}

func TestFinalizeDescartaSegmentosMinusculos(t *testing.T) {
	requireFFmpeg(t)
	dir := t.TempDir()
	real := filepath.Join(dir, "reuniao.part1.wav")
	makeWav(t, real, 2)
	tiny := filepath.Join(dir, "reuniao.part2.wav")
	if err := os.WriteFile(tiny, make([]byte, 44), 0o644); err != nil { // só cabeçalho
		t.Fatal(err)
	}

	out := filepath.Join(dir, "reuniao.wav")
	rec := newRecorderWithSegs(out, []string{real, tiny})
	if err := rec.Finalize(out); err != nil {
		t.Fatal(err)
	}
	// com o minúsculo descartado, sobra 1 segmento válido (~2s)
	if d := duration(t, out); d < 1.9 || d > 2.1 {
		t.Fatalf("duração = %.3fs, esperado ~2s (minúsculo descartado)", d)
	}
	if _, err := os.Stat(tiny); !os.IsNotExist(err) {
		t.Errorf("segmento minúsculo %s deveria ter sido removido", tiny)
	}
}

func TestFinalizeNadaGravado(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "reuniao.wav")
	rec := newRecorderWithSegs(out, nil)
	if err := rec.Finalize(out); err == nil {
		t.Fatal("esperava erro 'nada gravado', veio nil")
	}
}

// TestRecorderSegmentadoReal exercita o ciclo completo com captura de áudio de
// verdade (monitor do sink): grava, pausa, retoma e finaliza, e confere que o
// WAV concatenado soma os dois segmentos. Pulado se não houver fonte de áudio.
func TestRecorderSegmentadoReal(t *testing.T) {
	requireFFmpeg(t)
	if _, err := defaultMonitor(); err != nil {
		t.Skipf("sem fonte de áudio: %v", err)
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "reuniao.wav")
	rec := NewRecorder(Options{IncludeSystem: true}, out)

	if err := rec.Resume(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1200 * time.Millisecond)
	if err := rec.Pause(); err != nil {
		t.Fatal(err)
	}
	if err := rec.Resume(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1200 * time.Millisecond)
	if err := rec.Finalize(out); err != nil {
		t.Fatal(err)
	}
	if d := duration(t, out); d < 1.8 || d > 3.2 {
		t.Fatalf("duração = %.3fs, esperado ~2.4s (2 segmentos de ~1.2s)", d)
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "reuniao.part*.wav")); len(m) != 0 {
		t.Errorf("segmentos não foram limpos: %v", m)
	}
}

func TestBuildArgsSemFonteErro(t *testing.T) {
	if _, err := buildArgs(Options{}, "x.wav"); err == nil {
		t.Fatal("esperava erro quando nem sistema nem mic estão habilitados")
	}
}

// TestStartSegmentMorteImediata: se o ffmpeg morre logo ao iniciar (aqui, diretório
// de saída inexistente), startSegment retorna erro em vez de um segmento "vivo".
func TestStartSegmentMorteImediata(t *testing.T) {
	requireFFmpeg(t)
	if _, err := defaultMonitor(); err != nil {
		t.Skipf("sem fonte de áudio: %v", err)
	}
	seg, err := startSegment(Options{IncludeSystem: true}, "/proc/nao-existe/foo.wav")
	if err == nil {
		seg.stop()
		t.Fatal("esperava erro de morte imediata do ffmpeg (saída inválida)")
	}
}

// TestNewRecorderExtensaoPadrao: caminho sem extensão vira .wav para os segmentos.
func TestNewRecorderExtensaoPadrao(t *testing.T) {
	r := NewRecorder(Options{}, "/tmp/reuniao")
	if r.ext != ".wav" {
		t.Fatalf("ext = %q, esperado .wav", r.ext)
	}
	if r.base != "/tmp/reuniao" {
		t.Fatalf("base = %q, esperado /tmp/reuniao", r.base)
	}
}
