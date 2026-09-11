package capture

import (
	"encoding/binary"
	"io"
	"math"
	"os/exec"
	"strconv"
	"sync"
	"syscall"
	"time"
)

// O medidor é um waveform ao vivo, puramente cosmético: um segundo ffmpeg lê as
// MESMAS fontes da gravação (mic+sistema, mixados), joga PCM cru num pipe, e o
// Go calcula a amplitude (RMS) por janela e a desenha como uma sparkline de
// blocos. Roda separado da gravação — se o tap falhar ou morrer, o WAV não é
// afetado. Nenhum erro daqui derruba a gravação.

const (
	meterSampleRate = 8000            // taxa do tap; loudness não precisa de mais
	meterWindow     = meterSampleRate / 20 // ~50 ms por coluna da sparkline
	meterRingMax    = 256            // histórico de níveis mantido
	meterLargura    = 24             // colunas exibidas na linha de status
	meterRefresh    = 66 * time.Millisecond // ~15 Hz de redesenho da linha
)

// glyphs vai do mais baixo ao mais alto (8 níveis).
var glyphs = []rune{'▁', '▂', '▃', '▄', '▅', '▆', '▇', '█'}

// nivelParaGlyph mapeia um nível normalizado [0,1] num dos 8 blocos.
func nivelParaGlyph(n float64) rune {
	if n < 0 {
		n = 0
	}
	if n > 1 {
		n = 1
	}
	i := int(n * float64(len(glyphs)))
	if i >= len(glyphs) {
		i = len(glyphs) - 1
	}
	return glyphs[i]
}

// rmsParaNivel converte a RMS bruta (0..32768) num nível perceptual [0,1].
// Abaixo de `piso` é silêncio (0); acima de `teto`, cheio (1). A raiz dá mais
// resolução aos volumes baixos, onde a fala normalmente fica.
func rmsParaNivel(rms float64) float64 {
	const piso = 300.0
	const teto = 8000.0
	if rms <= piso {
		return 0
	}
	n := math.Sqrt((rms - piso) / (teto - piso))
	if n > 1 {
		n = 1
	}
	return n
}

// sparkline desenha os últimos `largura` níveis como blocos, alinhados à direita
// (mais recente à direita); preenche a esquerda com espaço quando há menos
// histórico que a largura.
func sparkline(niveis []float64, largura int) string {
	if largura <= 0 {
		return ""
	}
	runes := make([]rune, 0, largura)
	inicio := 0
	if len(niveis) > largura {
		inicio = len(niveis) - largura
	}
	usados := niveis[inicio:]
	for i := 0; i < largura-len(usados); i++ {
		runes = append(runes, ' ')
	}
	for _, n := range usados {
		runes = append(runes, nivelParaGlyph(n))
	}
	return string(runes)
}

// meter orquestra o tap ffmpeg e acumula os níveis num ring buffer.
type meter struct {
	opts Options

	mu     sync.Mutex
	niveis []float64
	cmd    *exec.Cmd
}

func newMeter(opts Options) *meter { return &meter{opts: opts} }

// start liga o tap e a goroutine leitora. Silencioso em qualquer erro — o
// medidor é cosmético e nunca deve impedir a gravação.
func (m *meter) start() {
	in, err := inputArgs(m.opts)
	if err != nil {
		return
	}
	args := append([]string{}, in...)
	args = append(args, "-ac", "1", "-ar", strconv.Itoa(meterSampleRate), "-f", "s16le", "pipe:1")

	cmd := exec.Command("ffmpeg", args...)
	// Próprio grupo de processos, como a gravação: o Ctrl+C do terminal não o
	// atinge; nós o matamos explicitamente no stop().
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	// cmd.Stderr nil => descartado (/dev/null).
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return
	}
	if err := cmd.Start(); err != nil {
		return
	}
	m.mu.Lock()
	m.cmd = cmd
	m.mu.Unlock()
	// Reap dentro da goroutine, só DEPOIS que ler() drenar até o EOF: chamar
	// cmd.Wait() com leitura do pipe em andamento é a race documentada do
	// StdoutPipe. stop() só mata; o EOF encerra ler() e então reapamos aqui.
	go func() {
		m.ler(stdout)
		cmd.Wait()
	}()
}

// ler consome PCM s16le mono e empurra um nível por janela (~50 ms).
func (m *meter) ler(r io.Reader) {
	buf := make([]byte, meterWindow*2)
	for {
		if _, err := io.ReadFull(r, buf); err != nil {
			return // pipe fechou (pausa/fim/erro): encerra a goroutine
		}
		var soma float64
		for i := 0; i+1 < len(buf); i += 2 {
			s := int16(binary.LittleEndian.Uint16(buf[i:]))
			soma += float64(s) * float64(s)
		}
		rms := math.Sqrt(soma / float64(meterWindow))
		m.push(rmsParaNivel(rms))
	}
}

func (m *meter) push(n float64) {
	m.mu.Lock()
	m.niveis = append(m.niveis, n)
	if len(m.niveis) > meterRingMax {
		m.niveis = m.niveis[len(m.niveis)-meterRingMax:]
	}
	m.mu.Unlock()
}

// stop mata o tap; a goroutine leitora vê o EOF, sai e faz o reap (cmd.Wait).
// Idempotente e seguro para chamar mais de uma vez.
func (m *meter) stop() {
	m.mu.Lock()
	cmd := m.cmd
	m.cmd = nil
	m.mu.Unlock()
	if cmd != nil && cmd.Process != nil {
		cmd.Process.Kill()
	}
}

// linha devolve a sparkline atual (cópia sob lock).
func (m *meter) linha() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return sparkline(m.niveis, meterLargura)
}
