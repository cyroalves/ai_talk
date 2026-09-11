// Package capture grava o áudio do sistema e/ou do microfone via ffmpeg,
// usando as fontes padrão do PulseAudio/PipeWire (descobertas com pactl).
//
// A gravação é feita em segmentos: cada pausa finaliza um WAV e cada retomada
// abre outro. No fim, os segmentos são concatenados num único WAV. Assim a
// pausa é confiável (o ffmpeg não pausa gravação num arquivo só) e, se algo
// travar no meio, o que já foi gravado não se perde.
package capture

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// startProbe é quanto esperamos, logo após iniciar o ffmpeg, para flagrar uma
// morte imediata (formato de saída inválido, device ocupado). Sem isso, a UI
// mostraria "gravando" enquanto nada é gravado, e a perda só apareceria no fim.
const startProbe = 250 * time.Millisecond

// stopTimeout limita a espera pelo ffmpeg sair após o "q"; se estourar, matamos
// o processo para não travar a interface.
const stopTimeout = 5 * time.Second

// minSegBytes descarta segmentos minúsculos (ex.: pausar/continuar em sequência
// rápida gera WAVs de poucos bytes que quebrariam o concat). 2 KiB ~= 60ms.
const minSegBytes = 2048

type Options struct {
	Output        string // caminho do WAV final (usado como base dos segmentos)
	IncludeSystem bool   // captura o áudio que sai nas caixas (monitor)
	IncludeMic    bool   // captura o microfone
	SampleRate    int    // padrão 16000 (o que o Whisper espera)
}

// inputArgs monta a parte de entrada do ffmpeg (fontes + amix), comum à gravação
// em arquivo e ao medidor de nível. Sem "-stats": em modo interativo a linha de
// status é nossa; deixamos só erros. Não inclui "-y" nem a saída.
func inputArgs(opts Options) ([]string, error) {
	if !opts.IncludeSystem && !opts.IncludeMic {
		return nil, fmt.Errorf("nada para capturar: habilite o sistema e/ou o microfone")
	}

	args := []string{"-loglevel", "error", "-nostats"}
	inputs := 0
	if opts.IncludeSystem {
		mon, err := defaultMonitor()
		if err != nil {
			return nil, err
		}
		args = append(args, "-f", "pulse", "-i", mon)
		inputs++
	}
	if opts.IncludeMic {
		mic, err := defaultMic()
		if err != nil {
			return nil, err
		}
		args = append(args, "-f", "pulse", "-i", mic)
		inputs++
	}
	if inputs == 2 {
		// Mistura sistema + microfone numa trilha só, sem normalizar volume.
		args = append(args, "-filter_complex",
			"amix=inputs=2:duration=longest:dropout_transition=0:normalize=0")
	}
	return args, nil
}

// buildArgs monta os argumentos do ffmpeg para gravar um segmento em `out`.
func buildArgs(opts Options, out string) ([]string, error) {
	sr := opts.SampleRate
	if sr == 0 {
		sr = 16000
	}
	in, err := inputArgs(opts)
	if err != nil {
		return nil, err
	}
	args := append([]string{"-y"}, in...)
	args = append(args,
		"-ac", "1",
		"-ar", fmt.Sprintf("%d", sr),
		"-c:a", "pcm_s16le",
		out,
	)
	return args, nil
}

// segment é um ffmpeg gravando um WAV. stop() finaliza o arquivo e espera o
// processo sair — só depois o WAV tem cabeçalho/dados válidos.
type segment struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	stderr *bytes.Buffer
	path   string
	errc   chan error
}

func startSegment(opts Options, out string) (*segment, error) {
	args, err := buildArgs(opts, out)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command("ffmpeg", args...)
	// Próprio process group: o Ctrl+C do terminal não atinge o ffmpeg; só o ata
	// recebe o sinal e o encerra explicitamente com "q" (saída limpa).
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	var errBuf bytes.Buffer
	cmd.Stderr = &errBuf
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("não consegui iniciar o ffmpeg (instalado?): %w", err)
	}
	errc := make(chan error, 1)
	go func() { errc <- cmd.Wait() }()
	// Flagra morte imediata do ffmpeg (ex.: saída sem formato reconhecível,
	// fonte de áudio ocupada) em vez de fingir que a gravação começou.
	select {
	case werr := <-errc:
		msg := strings.TrimSpace(errBuf.String())
		if msg == "" && werr != nil {
			msg = werr.Error()
		}
		return nil, fmt.Errorf("ffmpeg encerrou ao iniciar a gravação: %s", msg)
	case <-time.After(startProbe):
	}
	return &segment{cmd: cmd, stdin: stdin, stderr: &errBuf, path: out, errc: errc}, nil
}

// stop pede ao ffmpeg para encerrar ("q") e bloqueia até ele sair, garantindo
// que o WAV está fechado antes de retornar. O sucesso é julgado pelo arquivo
// gerado, não pelo exit code: se o ffmpeg tiver saído por sinal (!=0) mas o WAV
// estiver íntegro, tudo certo; só falha se não houver arquivo utilizável.
func (s *segment) stop() error {
	io.WriteString(s.stdin, "q\n")
	var waitErr error
	select {
	case waitErr = <-s.errc:
	case <-time.After(stopTimeout):
		s.cmd.Process.Kill() // ffmpeg ignorou o "q"; força e colhe o Wait
		waitErr = <-s.errc
	}
	if fi, err := os.Stat(s.path); err == nil && fi.Size() > minSegBytes {
		return nil
	}
	if waitErr != nil {
		return fmt.Errorf("ffmpeg: %w\n%s", waitErr, strings.TrimSpace(s.stderr.String()))
	}
	return nil // arquivo minúsculo/ausente sem erro; Finalize descarta depois
}

// Recorder orquestra a gravação em segmentos e a concatenação final.
// Não é seguro para uso concorrente; chame os métodos de uma goroutine só.
type Recorder struct {
	opts Options
	base string   // caminho final sem extensão; segmentos = base + ".partN.wav"
	ext  string   // extensão do arquivo final (ex.: ".wav")
	segs []string // segmentos já finalizados
	cur  *segment // segmento em gravação (nil se pausado/parado)
	n    int
}

func NewRecorder(opts Options, finalOut string) *Recorder {
	ext := filepath.Ext(finalOut)
	if ext == "" {
		ext = ".wav" // sem extensão o ffmpeg não sabe o formato do segmento
	}
	return &Recorder{
		opts: opts,
		base: strings.TrimSuffix(finalOut, filepath.Ext(finalOut)),
		ext:  ext,
	}
}

// Recording informa se há um segmento gravando agora.
func (r *Recorder) Recording() bool { return r.cur != nil }

// Resume abre um novo segmento. No-op se já estiver gravando.
func (r *Recorder) Resume() error {
	if r.cur != nil {
		return nil
	}
	r.n++
	path := fmt.Sprintf("%s.part%d%s", r.base, r.n, r.ext)
	seg, err := startSegment(r.opts, path)
	if err != nil {
		return err
	}
	r.cur = seg
	return nil
}

// Pause finaliza o segmento atual e espera o ffmpeg fechar o arquivo. No-op se
// já estiver pausado.
func (r *Recorder) Pause() error {
	if r.cur == nil {
		return nil
	}
	seg := r.cur
	r.cur = nil
	if err := seg.stop(); err != nil {
		os.Remove(seg.path) // segmento provavelmente corrompido; descarta
		return err
	}
	r.segs = append(r.segs, seg.path)
	return nil
}

// Finalize encerra a gravação (parando o segmento vivo, se houver), concatena
// os segmentos válidos em `out` e remove os intermediários.
func (r *Recorder) Finalize(out string) error {
	if err := r.Pause(); err != nil {
		return err
	}
	var good []string
	for _, s := range r.segs {
		if fi, err := os.Stat(s); err == nil && fi.Size() > minSegBytes {
			good = append(good, s)
		} else {
			os.Remove(s) // vazio/minúsculo: não entra no concat
		}
	}
	r.segs = nil
	if len(good) == 0 {
		return fmt.Errorf("nada gravado")
	}
	if len(good) == 1 {
		return os.Rename(good[0], out) // um segmento só: renomeia, sem reencodar
	}
	if err := concat(good, out); err != nil {
		// Não apaga os segmentos: eles são WAVs válidos e permitem recuperar a
		// gravação na mão. Mostra os caminhos.
		fmt.Fprintln(os.Stderr, "⚠️  concat falhou; segmentos preservados para recuperação manual:")
		for _, s := range good {
			fmt.Fprintf(os.Stderr, "     %s\n", s)
		}
		return err
	}
	for _, s := range good {
		os.Remove(s)
	}
	return nil
}

// Cancel para o segmento atual e remove todos os arquivos intermediários.
func (r *Recorder) Cancel() {
	if r.cur != nil {
		r.cur.stop()
		os.Remove(r.cur.path)
		r.cur = nil
	}
	for _, s := range r.segs {
		os.Remove(s)
	}
	r.segs = nil
}

// concat junta os WAVs (mesmo formato) num arquivo só via demuxer concat, sem
// reencodar (-c copy). Instantâneo.
func concat(segs []string, out string) error {
	list, err := os.CreateTemp("", "ata_concat_*.txt")
	if err != nil {
		return err
	}
	defer os.Remove(list.Name())
	for _, s := range segs {
		abs, err := filepath.Abs(s)
		if err != nil {
			list.Close()
			return err
		}
		// Dentro de aspas simples, o ' vira '\'' (escape do demuxer concat).
		fmt.Fprintf(list, "file '%s'\n", strings.ReplaceAll(abs, "'", `'\''`))
	}
	if err := list.Close(); err != nil {
		return err
	}
	cmd := exec.Command("ffmpeg", "-y", "-loglevel", "error", "-nostats",
		"-f", "concat", "-safe", "0", "-i", list.Name(), "-c", "copy", out)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("concat dos segmentos falhou: %w", err)
	}
	return nil
}

func defaultMonitor() (string, error) {
	out, err := exec.Command("pactl", "get-default-sink").Output()
	if err != nil {
		return "", fmt.Errorf("pactl get-default-sink: %w", err)
	}
	sink := strings.TrimSpace(string(out))
	if sink == "" {
		return "", fmt.Errorf("não encontrei o sink padrão do PulseAudio/PipeWire")
	}
	return sink + ".monitor", nil
}

func defaultMic() (string, error) {
	out, err := exec.Command("pactl", "get-default-source").Output()
	if err != nil {
		return "", fmt.Errorf("pactl get-default-source: %w", err)
	}
	src := strings.TrimSpace(string(out))
	if src == "" {
		return "", fmt.Errorf("não encontrei o microfone padrão")
	}
	return src, nil
}
