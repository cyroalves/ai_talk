# ata

Grava uma reunião, transcreve **localmente** (Whisper, grátis e offline) e gera a **ata**
com o Claude Code que você já tem instalado (`claude -p`).

Você também tem opção de utilizar o Ollama caso não tenha o claude, ou seus tokens tenham acabado rs

Binário único em Go, orquestrando `ffmpeg` + `whisper.cpp` + `claude`.

## Início rápido

```bash
# 1. instalar (uma vez) — detalhes em docs/setup.md
go build -o ata ./cmd/ata

# 2. usar
./ata tudo        # grava -> [f] finaliza -> transcreve -> gera docs/outputs/ata_*.md
                  # durante a gravação: [p] pausa  [c] continua  [f] finaliza  [x] descarta
./ata importar reuniao.m4a   # já gravou no iPhone? converte -> transcreve -> gera a ata
```

## Documentação

- [docs/setup.md](docs/setup.md) — instalação (Whisper, modelo, Claude Code, build)
- [docs/uso.md](docs/uso.md) — comandos, flags e variáveis de ambiente
- [docs/arquitetura.md](docs/arquitetura.md) — como funciona e por que cada escolha
- [docs/roadmap.md](docs/roadmap.md) — estado atual, ideias e pendências

## Como funciona

```
ffmpeg (sistema+mic) ──► whisper.cpp (local) ──► claude -p (Claude Code) ──► ata.md
      captura                transcrição               ata (LLM)
```

Custo: só a etapa da ata usa LLM, e ela reusa a sua assinatura do Claude Code. Áudio e
transcrição são grátis e offline.

## Ajustar a ata

O binário já traz um prompt padrão embutido
([`internal/summarize/default_prompt.md`](internal/summarize/default_prompt.md)). Para
customizar, copie-o para `prompts/ata_system.md` e edite — é onde você define o foco no que
importa para a sua empresa e ignora conversa fiada. Não precisa recompilar.

Os modos `spec` e `requisitos` precisam dos arquivos correspondentes em `prompts/`; há
exemplos prontos em [`prompts/exemplos/`](prompts/exemplos/).
