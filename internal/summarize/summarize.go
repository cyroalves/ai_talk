// Package summarize gera a ata a partir da transcrição. Suporta dois backends:
// "claude" (Claude Code em modo headless, claude -p — reusa a sessão/assinatura,
// sem API key) e "ollama" (LLM local via HTTP, grátis/offline).
package summarize

import (
	"bytes"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"time"
)

//go:embed default_prompt.md
var defaultPrompt string

// LoadPrompt resolve o prompt na ordem: caminho explícito -> ./prompts/ata_system.md
// -> prompt embutido no binário. Isso permite iterar no prompt sem recompilar.
func LoadPrompt(path string) (string, error) {
	if path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("prompt %q: %w", path, err)
		}
		return string(b), nil
	}
	if b, err := os.ReadFile("prompts/ata_system.md"); err == nil {
		return string(b), nil
	}
	return defaultPrompt, nil
}

type Options struct {
	Transcript string // texto da transcrição
	Prompt     string // instruções da ata
	Date       string // data da ata (DD/MM/AAAA); vazio = data do sistema

	Backend   string // "claude" (padrão) ou "ollama"
	ClaudeBin string // executável do Claude Code (padrão: claude)
	Model     string // modelo do Claude; vazio = padrão do Claude Code

	OllamaURL    string // endpoint do Ollama (padrão: http://localhost:11434)
	OllamaModel  string // modelo local (padrão: gemma3:12b)
	OllamaNumCtx int    // janela de contexto (padrão: 16384)
}

// Summarize monta o prompt final (instruções + data injetada — o Whisper não
// sabe a data da reunião) e delega ao backend escolhido.
func Summarize(opts Options) (string, error) {
	if opts.Date == "" {
		opts.Date = time.Now().Format("02/01/2006")
	}
	prompt := opts.Prompt + fmt.Sprintf(
		"\n\n## Data\nA data de hoje é %s (data do sistema, DD/MM/AAAA). Use exatamente "+
			"essa data no campo \"_Data:_\" do cabeçalho, a menos que a transcrição cite "+
			"explicitamente outra data para a reunião.", opts.Date)

	switch opts.Backend {
	case "", "claude":
		return summarizeClaude(prompt, opts)
	case "ollama":
		return summarizeOllama(prompt, opts)
	default:
		return "", fmt.Errorf("backend desconhecido %q (use claude ou ollama)", opts.Backend)
	}
}

// summarizeClaude passa as instruções via -p e a transcrição via stdin.
func summarizeClaude(prompt string, opts Options) (string, error) {
	if opts.ClaudeBin == "" {
		opts.ClaudeBin = "claude"
	}
	args := []string{"-p", prompt, "--output-format", "text"}
	if opts.Model != "" {
		args = append(args, "--model", opts.Model)
	}
	cmd := exec.Command(opts.ClaudeBin, args...)
	cmd.Stdin = bytes.NewReader([]byte(opts.Transcript))
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("claude -p falhou (está logado no Claude Code?): %w", err)
	}
	return out.String(), nil
}
