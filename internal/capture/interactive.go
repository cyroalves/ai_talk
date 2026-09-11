package capture

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"sync"
	"time"
)

// ErrCancelado é retornado quando o usuário descarta a gravação (tecla 'x',
// confirmada) em vez de finalizá-la. O chamador deve encerrar sem gerar a ata.
var ErrCancelado = errors.New("gravação descartada")

// Record grava até o usuário finalizar e escreve o WAV em finalOut. Se o stdin
// for um terminal, habilita os controles interativos (pausar/continuar/
// finalizar por tecla). Caso contrário (pipe/CI), grava um segmento único até
// receber Ctrl+C (SIGINT). Gerencia sinais e o estado do terminal internamente.
func Record(opts Options, finalOut string) error {
	opts.Output = finalOut
	if stdinIsTTY() {
		return recordInteractive(opts, finalOut)
	}
	return recordSimple(opts, finalOut)
}

func stdinIsTTY() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// recordSimple: um segmento, encerrado por Ctrl+C. Sem controles interativos.
func recordSimple(opts Options, finalOut string) error {
	rec := NewRecorder(opts, finalOut)
	if err := rec.Resume(); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	fmt.Fprintf(os.Stderr, "🎙️  Gravando (%s) — Ctrl+C para encerrar e gerar a ata...\n", finalOut)
	<-ctx.Done()
	stop()
	fmt.Fprintln(os.Stderr, "⏹  Encerrando...")
	return rec.Finalize(finalOut)
}

// recordInteractive: controles por tecla única. O terminal entra em modo cbreak
// (via stty) e é SEMPRE restaurado ao sair — inclusive em erro ou Ctrl+C — para
// não deixar o shell inutilizável.
func recordInteractive(opts Options, finalOut string) error {
	// Captura SIGINT ANTES de mexer no terminal: em cbreak o ISIG continua ativo,
	// então Ctrl+C vira SIGINT e precisamos tratá-lo para restaurar o terminal
	// antes de sair. Instalar o handler primeiro fecha a janela em que um Ctrl+C
	// logo após o cbreak mataria o processo com o terminal ainda cru.
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt)
	defer signal.Stop(sig)

	saved, err := makeCbreak()
	if err != nil {
		// Sem cbreak não há tecla única; cai no modo por sinal.
		signal.Stop(sig) // libera o SIGINT antes do recordSimple instalar o seu
		return recordSimple(opts, finalOut)
	}
	var once sync.Once
	restore := func() { once.Do(func() { restoreTTY(saved) }) }
	defer restore()

	rec := NewRecorder(opts, finalOut)
	if err := rec.Resume(); err != nil {
		restore()
		return err
	}

	// Waveform ao vivo (cosmético): tap independente das mesmas fontes. Ligado
	// junto com a gravação; parado ao pausar/finalizar. Nunca afeta o WAV.
	mtr := newMeter(opts)
	mtr.start()
	defer mtr.stop()

	keys := make(chan byte, 8)
	go readKeys(os.Stdin, keys)

	started := time.Now()
	var accumulated time.Duration // tempo gravado antes da pausa atual
	elapsed := func() time.Duration {
		if rec.Recording() {
			return accumulated + time.Since(started)
		}
		return accumulated
	}

	fmt.Fprintln(os.Stderr, "🎙️  Gravando.  [p] pausar   [c] continuar   [f] finalizar   [x] descartar   (Ctrl+C também finaliza)")
	ticker := time.NewTicker(meterRefresh) // ~15 Hz para o waveform acompanhar o áudio
	defer ticker.Stop()

	finalize := false
	confirmingDiscard := false
	draw := func() {
		if confirmingDiscard {
			fmt.Fprint(os.Stderr, "\r\033[K❓ descartar a gravação? [s/N] ")
			return
		}
		wave := ""
		if rec.Recording() {
			wave = mtr.linha()
		}
		render(rec.Recording(), elapsed(), wave)
	}

	// endEarly registra um erro no meio da sessão e finaliza o que já foi gravado
	// em vez de abortar — assim os segmentos anteriores não se perdem.
	endEarly := func(acao string, err error) {
		fmt.Fprintf(os.Stderr, "\r\033[K⚠️  erro ao %s: %v — finalizando o que já foi gravado.\n", acao, err)
		finalize = true
	}

	draw()
loop:
	for {
		select {
		case <-sig: // Ctrl+C finaliza e salva (nunca perde a reunião por reflexo)
			finalize = true
			break loop

		case <-ticker.C:
			draw()

		case k, ok := <-keys:
			if !ok { // stdin fechou (EOF): finaliza com o que houver
				finalize = true
				break loop
			}
			if confirmingDiscard {
				if k == 's' || k == 'S' {
					rec.Cancel()
					restore()
					fmt.Fprintln(os.Stderr, "\r\033[K✋ Descartado — nada foi salvo.")
					return ErrCancelado
				}
				confirmingDiscard = false
			} else {
				switch k {
				case 'p', 'P':
					if rec.Recording() {
						accumulated += time.Since(started) // conta antes do Pause bloquear
						if err := rec.Pause(); err != nil {
							endEarly("pausar", err)
							break loop
						}
						mtr.stop() // pausado não captura: waveform congela
					}
				case 'c', 'C':
					if !rec.Recording() {
						if err := rec.Resume(); err != nil {
							endEarly("retomar", err)
							break loop
						}
						started = time.Now()
						mtr.start()
					}
				case 'f', 'F':
					finalize = true
					break loop
				case 'x', 'X':
					confirmingDiscard = true
				case 3: // Ctrl+C via byte (terminais com ISIG desativado): também finaliza
					finalize = true
					break loop
				}
			}
			draw()
		}
	}

	mtr.stop() // encerra o tap antes de restaurar o terminal / concatenar
	restore()  // restaura o terminal antes da fase de transcrição/ata
	if !finalize {
		return ErrCancelado
	}
	fmt.Fprintf(os.Stderr, "\r\033[K⏹  Encerrando gravação (%s).\n", elapsed().Round(time.Second))
	return rec.Finalize(finalOut)
}

// render desenha a linha de status, sobrescrevendo a anterior (\r + limpa até o
// fim da linha). Escreve em stderr para manter o stdout limpo.
func render(recording bool, d time.Duration, wave string) {
	d = d.Round(time.Second)
	m := int(d.Minutes())
	s := int(d.Seconds()) % 60
	status := "⏸  pausado "
	if recording {
		status = "●  gravando"
	}
	if wave != "" {
		fmt.Fprintf(os.Stderr, "\r\033[K%s  %02d:%02d  %s", status, m, s, wave)
		return
	}
	fmt.Fprintf(os.Stderr, "\r\033[K%s  %02d:%02d", status, m, s)
}

// readKeys lê o stdin byte a byte (em cbreak, cada tecla chega na hora) e os
// envia pelo canal. Fecha o canal em EOF/erro.
func readKeys(r io.Reader, ch chan<- byte) {
	buf := make([]byte, 1)
	for {
		n, err := r.Read(buf)
		if n > 0 {
			ch <- buf[0]
		}
		if err != nil {
			close(ch)
			return
		}
	}
}

// makeCbreak coloca o terminal em modo cbreak (sem eco, sem buffer de linha,
// sinais preservados) e devolve as configurações originais para restaurar.
// Usa stty, operando sobre o stdin (que precisa ser o terminal).
func makeCbreak() (saved string, err error) {
	g := exec.Command("stty", "-g")
	g.Stdin = os.Stdin
	out, err := g.Output()
	if err != nil {
		return "", err
	}
	saved = string(out)
	saved = trimNL(saved)

	set := exec.Command("stty", "-icanon", "-echo", "min", "1", "time", "0")
	set.Stdin = os.Stdin
	if err := set.Run(); err != nil {
		return "", err
	}
	return saved, nil
}

func restoreTTY(saved string) {
	if saved == "" {
		return
	}
	c := exec.Command("stty", saved)
	c.Stdin = os.Stdin
	c.Run()
}

func trimNL(s string) string {
	for len(s) > 0 && (s[len(s)-1] == '\n' || s[len(s)-1] == '\r') {
		s = s[:len(s)-1]
	}
	return s
}
