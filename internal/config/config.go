// Package config resolve os valores padrão do ata a partir de variáveis de
// ambiente, com fallback para caminhos e binários sensatos.
package config

import (
	"os"
	"path/filepath"
	"strconv"
)

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func home() string {
	h, _ := os.UserHomeDir()
	return h
}

// DataDir é onde ficam os modelos do Whisper e afins.
func DataDir() string {
	return env("AI_TALK_DATA", filepath.Join(home(), ".local", "share", "ai_talk"))
}

// WhisperModel é o caminho do modelo GGML do Whisper.
func WhisperModel() string {
	return env("AI_TALK_WHISPER_MODEL", filepath.Join(DataDir(), "models", "ggml-medium.bin"))
}

// WhisperBin é o executável do whisper.cpp (padrão: whisper-cli no PATH).
func WhisperBin() string { return env("AI_TALK_WHISPER_BIN", "whisper-cli") }

// ClaudeBin é o executável do Claude Code (padrão: claude no PATH).
func ClaudeBin() string { return env("AI_TALK_CLAUDE_BIN", "claude") }

// Lang é o idioma passado ao Whisper.
func Lang() string { return env("AI_TALK_LANG", "pt") }

// Model é o modelo do Claude a usar; vazio = o padrão configurado no Claude Code.
func Model() string { return env("AI_TALK_MODEL", "") }

// Backend escolhe quem gera a ata: "claude" (padrão, melhor qualidade) ou
// "ollama" (LLM local, grátis/offline).
func Backend() string { return env("AI_TALK_BACKEND", "claude") }

// OutDir é a pasta das saídas finais (.md gerados), relativa à pasta atual.
func OutDir() string { return env("AI_TALK_OUT_DIR", filepath.Join("docs", "outputs")) }

// TmpDir é a pasta dos intermediários (WAV da gravação, TXT da transcrição),
// relativa à pasta atual.
func TmpDir() string { return env("AI_TALK_TMP_DIR", "tmp") }

// OllamaURL é o endpoint HTTP do Ollama.
func OllamaURL() string { return env("AI_TALK_OLLAMA_URL", "http://localhost:11434") }

// OllamaModel é o modelo local usado pelo backend ollama.
func OllamaModel() string { return env("AI_TALK_OLLAMA_MODEL", "gemma3:12b") }

// OllamaNumCtx é a janela de contexto pedida ao Ollama. O padrão do Ollama
// (4096) trunca a transcrição silenciosamente — nunca confiar nele.
// 24576 comporta ~1h de reunião, mas sem folga: uma reunião de 58 min rende
// ~48 KB de transcrição (~16 mil tokens) e a saída consome outros 3 a 6 mil.
// Passando disso, suba AI_TALK_OLLAMA_NUM_CTX (o guard em summarize/ollama.go
// avisa em vez de deixar truncar). Não é o padrão porque contexto maior custa
// VRAM — num modelo 12B em GPU de 8 GB já é o limite.
func OllamaNumCtx() int {
	if n, err := strconv.Atoi(os.Getenv("AI_TALK_OLLAMA_NUM_CTX")); err == nil && n > 0 {
		return n
	}
	return 24576
}
