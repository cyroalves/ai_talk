# Roadmap / notas de desenvolvimento

Doc leve pra retomar o desenvolvimento a qualquer momento. Fica no repo (versionado,
portátil), diferente do plano do assistente que vive em `~/.claude/plans/`.

## Estado atual

- **Gravação interativa segmentada** (feito). Num terminal: `p` pausa, `c` continua,
  `f` finaliza (Ctrl+C também), `x` descarta com confirmação. Fora de terminal (pipe/CI):
  um trecho único, Ctrl+C finaliza. Detalhes em [arquitetura.md](arquitetura.md).
- Pipeline: captura (ffmpeg, segmentos + concat) → transcrição (whisper.cpp) → ata
  (`claude -p`). Tudo por subprocesso; binário Go único, sem dependências externas.
- **Backend de LLM local pra ata** (feito). `AI_TALK_BACKEND=ollama` gera a ata via
  HTTP API do Ollama (default `gemma3:12b`, `num_ctx` 24576 via `AI_TALK_OLLAMA_NUM_CTX`).
  Se a transcrição não couber na janela, o `ata` falha com erro claro em vez de truncar.
  Default continua `claude`. Contexto histórico em [handoff-ata-local.md](handoff-ata-local.md).
- **Tipos de saída + seleção interativa** (feito). Além da ata, prompts de `spec` e
  `requisitos` em `prompts/`. `--modo ata,spec,requisitos` (ou menu por vírgula num
  terminal) gera vários docs de uma gravação/transcrição; `--backend claude|ollama` idem.
  Precedência flag > menu (TTY) > default/env. Lógica pura e testada em `cmd/ata/selecao.go`.
- **Waveform ao vivo na gravação** (feito). Tap ffmpeg independente (só exibição) desenha
  uma sparkline de RMS na linha de status. Desacoplado do WAV. Ver [arquitetura.md](arquitetura.md).

- **Importar áudio externo** (feito). `ata importar <audio>` aceita `.m4a` do iPhone e
  demais formatos do ffmpeg; `ata transcrever` também. Ver [uso.md](uso.md).

## Ideias / pendências (não bloqueantes)

- **ffmpeg órfão em crash** — se o `ata` for morto com SIGKILL/OOM, o ffmpeg (em process
  group próprio) continua gravando. Mitigável com `Pdeathsig: SIGKILL` +
  `runtime.LockOSThread` na goroutine que faz o spawn. Adiado por ser raro.
- **Recuperar `.partN.wav` após crash** — hoje é manual (ver "Limitações" na arquitetura).
  Um `ata recuperar` que detecta e concatena trechos órfãos seria conveniente; avaliar se
  o incômodo aparece na prática antes de construir.
- **Colisão de nome no mesmo minuto** — `stamp` tem granularidade de minuto; duas execuções
  no mesmo minuto compartilham o prefixo dos segmentos. Adicionar segundos ao `stamp`.
- **Linha de status quando stderr não é TTY** — o check de terminal é no stdin; rodar com
  `2>log` num terminal joga escapes/emoji no log. Cosmético.

## Ideias descartadas (registradas p/ não reabrir sem motivo)

- **Skill/agent do Claude Code na etapa da ata** — atrelaria o binário à stack do Claude
  Code e mataria a portabilidade (poder trocar `claude` por outro CLI de LLM via
  `AI_TALK_CLAUDE_BIN`). O benefício prático (prompt rico) já vem de `prompts/ata_system.md`.
  Se um dia quiser contexto mais rico de forma agnóstica: o binário concatenar vários
  arquivos de prompt/referência (só leitura de arquivo, funciona com qualquer LLM CLI).

## Diarização (quem falou o quê)

Não implementado (sem diarização). Encaixaria uma etapa (ex.: `pyannote`) entre captura e
transcrição. É a limitação de maior valor se um dia precisar de autoria das falas.
