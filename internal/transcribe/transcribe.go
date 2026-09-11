// Package transcribe converte um WAV em texto usando o whisper.cpp (whisper-cli),
// rodando 100% local e offline.
package transcribe

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

type Options struct {
	WavPath string // WAV de entrada (16kHz mono, idealmente)
	OutTxt  string // .txt de saída
	Model   string // caminho do modelo GGML
	Lang    string // idioma (ex.: "pt")
	Binary  string // executável do whisper.cpp (padrão: whisper-cli)
}

// Transcribe roda o whisper-cli e escreve a transcrição em OutTxt.
func Transcribe(opts Options) error {
	if opts.Binary == "" {
		opts.Binary = "whisper-cli"
	}
	if opts.Lang == "" {
		opts.Lang = "pt"
	}
	if _, err := os.Stat(opts.Model); err != nil {
		return fmt.Errorf("modelo do Whisper não encontrado em %q — veja docs/setup.md: %w", opts.Model, err)
	}

	// -otxt grava <prefixo>.txt; -nt remove os timestamps (texto limpo p/ a ata).
	// -mc 0 zera o contexto de texto entre janelas. Com o padrão (-1) o Whisper
	// realimenta o texto que ele mesmo acabou de gerar como prompt da janela
	// seguinte e, em reunião longa, entra em loop degenerado: repete a mesma
	// frase ou despeja "[♫]" até o fim do áudio, perdendo metade da reunião.
	// Custa um pouco de consistência em nomes próprios e pontuação — troca certa.
	prefix := strings.TrimSuffix(opts.OutTxt, ".txt")
	args := []string{
		"-m", opts.Model,
		"-f", opts.WavPath,
		"-l", opts.Lang,
		"-mc", "0",
		"-otxt",
		"-nt",
		"-of", prefix,
	}
	cmd := exec.Command(opts.Binary, args...)
	cmd.Stdout = os.Stderr // progresso vai pro stderr, não polui a saída
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s falhou (instalado? veja docs/setup.md): %w", opts.Binary, err)
	}
	return nil
}
