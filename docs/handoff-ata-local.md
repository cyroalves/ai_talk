# Handoff — ata 100% local (backend de LLM grátis/offline)

## Objetivo

Hoje o pipeline é: captura (ffmpeg) → transcrição (whisper.cpp, **já local/grátis**) →
ata (`claude -p`, usa a assinatura do Claude Code). Falta fechar a última etapa: um
**backend de LLM local** pra gerar a ata sem depender do `claude`, deixando o pipeline
inteiro offline e sem custo.

Não é pra substituir o Claude — é pra **adicionar uma opção** selecionável por env var.
Default continua `claude` (qualidade melhor); backend local vira alternativa grátis/offline.

## Hardware alvo (referência)

RTX 3070 (**8 GB VRAM**) + 32 GB RAM. O teto real é a VRAM, não a RAM.

Modelos que cabem e servem pra ata em PT-BR (Q4, via Ollama):
- **`gemma3:12b`** — recomendado. PT-BR ótimo, contexto 128k, cabe melhor que Qwen 14B.
- **`qwen3:14b`** — melhor qualidade de raciocínio, cabe apertado (offload parcial p/ RAM).
- **`qwen3:8b` / `gemma3:4b`** — folgados e rápidos, bons pra rascunho.

Modelos 27B+ e 70B: não valem nessa placa (offload pesado → lentos demais).

## Onde mexer

- `internal/summarize/summarize.go` — hoje `Summarize()` monta args do `claude`
  (`-p`, `--output-format text`, `--model`) e passa a transcrição via stdin.
  Está **acoplado às flags do Claude**, então trocar `AI_TALK_CLAUDE_BIN` por outro CLI
  não funciona limpo. Aqui entra a abstração de backend.
- `internal/config/config.go` — adicionar as env vars novas (ver abaixo).
- `docs/uso.md` e `docs/setup.md` — documentar o backend local (instalar Ollama, baixar modelo).
- `docs/roadmap.md` — mover a pendência pra "feito" quando concluir.

## Desenho proposto

Introduzir um **backend selecionável** via `AI_TALK_BACKEND`:

- `claude` (default) → caminho atual, inalterado.
- `ollama` → gera a ata via Ollama local.

O `LoadPrompt` e a injeção da data (linhas 51–54 do summarize.go) são **agnósticos** e
devem ser reaproveitados por ambos os backends — não duplicar.

### Backend `ollama` — usar a HTTP API, não o CLI

A transcrição é grande (o exemplo real tem ~44 KB ≈ 12–15k tokens). Passar isso como
argumento de linha de comando do `ollama run` é frágil (quoting, limite de arg). Use a
**HTTP API** — é `net/http` da stdlib, **sem dependência externa nova** (mantém a
filosofia do projeto de binário Go único):

```
POST http://localhost:11434/api/chat
{
  "model": "gemma3:12b",
  "messages": [
    { "role": "system", "content": "<prompt da ata + data injetada>" },
    { "role": "user",   "content": "<transcrição>" }
  ],
  "stream": false,
  "options": { "num_ctx": 16384, "temperature": 0.2 }
}
```

Resposta: `.message.content` é a ata.

### ⚠️ Gotcha crítico: `num_ctx`

O Ollama por padrão usa `num_ctx` baixo (2048/4096). Com uma transcrição de reunião,
**ele trunca silenciosamente** e a ata sai baseada só no comecinho da reunião — bug
difícil de perceber. **Sempre** setar `num_ctx` suficiente (≥ 16384 para uma reunião
de ~40 min; regra: ~1 token por 3–4 chars da transcrição, com folga).

Trade-off na 3070: `num_ctx` maior = mais VRAM. Com 12B Q4 + 16k ctx nos 8 GB vai ter
offload pra RAM (mais lento, mas funciona). Deixar `num_ctx` como env var pra ajuste fino.

## Env vars novas (em config.go)

| Var | Default | Função |
|---|---|---|
| `AI_TALK_BACKEND` | `claude` | `claude` \| `ollama` |
| `AI_TALK_OLLAMA_URL` | `http://localhost:11434` | endpoint do Ollama |
| `AI_TALK_OLLAMA_MODEL` | `gemma3:12b` | modelo local |
| `AI_TALK_OLLAMA_NUM_CTX` | `16384` | janela de contexto (ver gotcha acima) |

## Setup do usuário (documentar em setup.md)

```bash
# instalar Ollama (uma vez)
curl -fsSL https://ollama.com/install.sh | sh
# baixar o modelo (uma vez, ~7 GB)
ollama pull gemma3:12b
# usar backend local
AI_TALK_BACKEND=ollama ./ata tudo
```

## Critérios de aceite

- `AI_TALK_BACKEND=ollama ./ata tudo` gera `ata_*.md` sem tocar no `claude`.
- Pipeline roda **offline** (desligar a rede depois de baixar o modelo e ainda funcionar).
- Transcrição longa (>40 KB) entra **inteira** — ata reflete o fim da reunião, não só o início
  (teste direto pro gotcha do `num_ctx`).
- Default sem env var continua usando `claude`, comportamento idêntico ao de hoje.
- Mesmo `prompts/ata_system.md` alimenta os dois backends (prompt não recompila).

## Fora de escopo (não fazer agora)

- Diarização (quem falou) — já registrado no roadmap, etapa separada.
- Backend OpenAI-compatible genérico (LM Studio, vLLM). A API do Ollama é quase
  OpenAI-compatible; se um dia quiser, dá pra generalizar o backend `ollama` para um
  `openai` apontando pra qualquer `base_url`. Anotar, não construir.
