# Setup

Instalação única. Depois é só usar (veja [uso.md](uso.md)).

> Os comandos de instalação abaixo são para **Arch/Manjaro** (`pacman`/`yay`), que é
> onde o `ata` foi desenvolvido. Em outra distro, troque pelo gerenciador equivalente.
> A captura de áudio depende de **PipeWire/PulseAudio** (`pactl`), então hoje só roda
> em Linux — ver "Limitações" em [arquitetura.md](arquitetura.md).

## 1. Pré-requisitos do sistema

```bash
which ffmpeg pactl   # captura de áudio
```

Se faltar o ffmpeg: `sudo pacman -S ffmpeg`.

## 2. Claude Code (o "motor" da ata)

O binário chama o `claude` em modo headless (`claude -p`). Ele **reusa a sua
assinatura do Claude Code** — sem API key, sem custo por token.

```bash
which claude          # deve existir (ex.: ~/.local/bin/claude)
claude -p "responda: ok"   # teste rápido; precisa estar logado
```

Se não estiver logado, rode `claude` uma vez e faça login.

## 3. Whisper (transcrição local, grátis e offline)

Precisamos do executável `whisper-cli` (do whisper.cpp) e de um modelo.

**Executável** (Manjaro):

```bash
yay -S whisper.cpp        # instala o binário whisper-cli
# ou compile: https://github.com/ggml-org/whisper.cpp
which whisper-cli
```

Se o nome do binário for diferente na sua instalação, aponte via
`AI_TALK_WHISPER_BIN` (veja [uso.md](uso.md)).

**Modelo** (baixe uma vez — `medium` é um bom equilíbrio p/ PT-BR, ~1.5GB):

```bash
mkdir -p ~/.local/share/ai_talk/models
wget -O ~/.local/share/ai_talk/models/ggml-medium.bin \
  https://huggingface.co/ggerganov/whisper.cpp/resolve/main/ggml-medium.bin
```

Opções: `ggml-small.bin` (mais leve/rápido), `ggml-large-v3.bin` (melhor, ~3GB).
Se usar outro, aponte via `AI_TALK_WHISPER_MODEL`.

## 3.5. Ollama (opcional — ata com LLM local, grátis/offline)

Alternativa ao Claude na etapa da ata (`AI_TALK_BACKEND=ollama`). Instalação única:

```bash
curl -fsSL https://ollama.com/install.sh | sh   # instala o Ollama
ollama pull gemma3:12b                          # baixa o modelo (~8 GB)
```

O `gemma3:12b` é o recomendado pra RTX 3070 (8 GB): PT-BR ótimo e contexto longo.
Outro modelo? Aponte via `AI_TALK_OLLAMA_MODEL`.

## 4. Compilar o `ata`

Precisa do Go instalado (`go version` deve responder; senão, veja
<https://go.dev/doc/install>):

```bash
cd ai_talk
go build -o ata ./cmd/ata
```

Isso gera um binário único `ata`. Opcional: `cp ata ~/.local/bin/` para chamar de qualquer lugar.

## 5. Teste de ponta a ponta

```bash
./ata tudo        # grava; fale algo; [f] finaliza; ele transcreve e gera a ata_*.md
```
