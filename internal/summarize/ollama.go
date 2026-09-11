package summarize

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// summarizeOllama gera a ata via HTTP API do Ollama (POST /api/chat).
// A transcrição vai no corpo da requisição — nada de argumento de CLI, que
// quebra com textos grandes.
func summarizeOllama(prompt string, opts Options) (string, error) {
	url := strings.TrimRight(opts.OllamaURL, "/")
	if url == "" {
		url = "http://localhost:11434"
	}
	model := opts.OllamaModel
	if model == "" {
		model = "gemma3:12b"
	}
	numCtx := opts.OllamaNumCtx
	if numCtx <= 0 {
		numCtx = 16384
	}
	// ~1 token por 3 chars em PT-BR; se a transcrição + prompt não couberem na
	// janela, o Ollama trunca em silêncio e a ata sai só do começo da reunião.
	// A reserva é para a saída, que entra no mesmo num_ctx: os documentos gerados
	// em docs/outputs/ vão de ~3 mil (ata) a ~6 mil tokens (requisitos), então
	// reservar 2048 deixava o próprio texto da ata ser truncado sem aviso.
	const reservaSaida = 6144
	if need := (len(prompt)+len(opts.Transcript))/3 + reservaSaida; need > numCtx {
		return "", fmt.Errorf(
			"transcrição grande demais para num_ctx=%d (estimados ~%d tokens); "+
				"aumente AI_TALK_OLLAMA_NUM_CTX", numCtx, need)
	}

	body, err := json.Marshal(map[string]any{
		"model": model,
		"messages": []map[string]string{
			{"role": "system", "content": prompt},
			{"role": "user", "content": opts.Transcript},
		},
		"stream": false,
		"options": map[string]any{
			"num_ctx":     numCtx,
			"temperature": 0.2,
		},
	})
	if err != nil {
		return "", err
	}

	// Modelo 12B com contexto cheio numa GPU de 8 GB leva vários minutos.
	client := &http.Client{Timeout: 30 * time.Minute}
	resp, err := client.Post(url+"/api/chat", "application/json", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("ollama em %s: %w (o serviço está rodando? `ollama serve`)", url, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("ollama respondeu %s: %s", resp.Status, strings.TrimSpace(string(raw)))
	}
	var out struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", fmt.Errorf("resposta inesperada do ollama: %w", err)
	}
	if strings.TrimSpace(out.Message.Content) == "" {
		return "", fmt.Errorf("ollama devolveu ata vazia (modelo %s baixado? `ollama pull %s`)", model, model)
	}
	return out.Message.Content, nil
}
