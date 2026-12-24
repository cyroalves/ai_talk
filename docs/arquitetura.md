# Arquitetura

O `ata` não tem dependências externas no binário (Go puro). Ele **orquestra três
programas** que já rodam localmente, cada um numa etapa:

```
┌──────────────┐   WAV    ┌──────────────┐   TXT    ┌──────────────┐   Markdown
│   CAPTURA    │ ───────► │ TRANSCRIÇÃO  │ ───────► │     ATA      │ ──────────► ata.md
│   ffmpeg     │  16kHz   │ whisper.cpp  │  texto   │  claude -p   │
│  (PipeWire)  │  mono    │  (offline)   │          │ (Claude Code)│
└──────────────┘          └──────────────┘          └──────────────┘
   sistema+mic               local, grátis            reusa sua assinatura
```

| Etapa | Programa | Custo | Onde no código |
|---|---|---|---|
| Captura | `ffmpeg` + `pactl` | grátis | `internal/capture` |
| Transcrição | `whisper-cli` (whisper.cpp) | grátis, offline | `internal/transcribe` |
| Ata | `claude -p` (Claude Code) | reusa a assinatura | `internal/summarize` |

## Por que subprocesso, e não SDK/API?

- **Áudio e transcrição** não têm "IA de LLM" — é DSP + um modelo de fala (Whisper). Ambos
  são ferramentas de linha de comando maduras; chamá-las por subprocesso é o caminho natural.
- **A ata** é a única etapa que usa LLM. Em vez de bater na API paga da Anthropic (que
  exige key e cobra por token), chamamos o `claude -p` já instalado — que usa a sua
  assinatura do Claude Code. Custo zero e sem gerenciar chave.
- Como não usamos SDK de LLM, a linguagem fica livre. Go foi escolhido por gerar um
  binário único limpo e por orquestrar processos muito bem.

## Detalhes de cada etapa

### Captura (`internal/capture`)
`pactl get-default-sink`/`get-default-source` descobrem as fontes padrão. O áudio do
sistema é o *monitor* do sink (`<sink>.monitor`). O ffmpeg grava as fontes ativas e, se
forem duas, mistura com `amix` numa trilha mono 16kHz (o formato que o Whisper espera).

A gravação é **segmentada**: cada trecho é um ffmpeg gravando um `*.partN.wav`. Pausar
finaliza o trecho atual (o `ata` escreve `q` na entrada do ffmpeg e espera o processo
sair — só então o WAV tem cabeçalho e dados válidos); continuar abre um trecho novo.
Finalizar concatena os trechos no WAV final pelo *demuxer* `concat` do ffmpeg com
`-c copy` (sem reencodar, instantâneo); com um trecho só, apenas renomeia. Trechos
minúsculos (< ~60 ms, de pausar/continuar em sequência) são descartados.

Cada ffmpeg roda no **próprio grupo de processos** (`Setpgid`), então o `Ctrl+C` do
terminal não chega até ele — quem controla o ffmpeg é sempre o `ata`, escrevendo `q` na
entrada dele (saída limpa do WAV). Logo após iniciar cada trecho, o `ata` sonda o
processo por ~250 ms: se o ffmpeg morre de cara (saída inválida, device ocupado), o erro
aparece na hora em vez de fingir que a gravação começou.

Os controles por tecla exigem um terminal: o `ata` põe o stdin em modo *cbreak*
(`stty -icanon -echo`) para ler uma tecla por vez, sem eco, e **sempre restaura** o
terminal ao sair — inclusive em erro ou `Ctrl+C`. No terminal, `f` (ou `Ctrl+C`) finaliza
e salva, e `x` descarta com confirmação. Fora de um terminal (pipe/CI), cai no modo
simples: um trecho único encerrado por `Ctrl+C`, que finaliza e gera a ata.

**Waveform ao vivo** (`internal/capture/meter.go`): em modo interativo, um *segundo*
ffmpeg lê as mesmas fontes (mic+sistema mixados) e emite PCM cru (`s16le pipe:1`); o Go
calcula a RMS por janela de ~50 ms, normaliza e desenha uma sparkline de blocos na linha
de status (~15 Hz). É deliberadamente **desacoplado da gravação**: um tap só de exibição,
no próprio process group, ligado no `Resume`/parado no `Pause`. Se ele morrer ou não
iniciar, o WAV não é afetado — por isso não se faz *tee* do pipe do ffmpeg que grava (o
backpressure poderia travar a escrita do WAV). Cosmético nunca pode corromper a reunião.

### Importação (`internal/importer`)
O `ata importar` troca a captura por um arquivo pronto (ex.: `.m4a` do iPhone): o ffmpeg
decodifica para WAV 16kHz mono e o resto do pipeline é o mesmo. A data da reunião vem do
`creation_time` via `ffprobe`, já que a gravação pode ser de outro dia. A data de
modificação do arquivo não é usada como fallback: costuma ser a do download.

### Transcrição (`internal/transcribe`)
Roda `whisper-cli -m <modelo> -f <wav> -l pt -mc 0 -otxt -nt`. `-nt` remove timestamps
para o texto sair limpo (a ata não precisa de marcações de tempo). Roda 100% local.

**Por que `-mc 0` (max-context zero).** O whisper.cpp, por padrão (`-mc -1`), usa o texto
das janelas anteriores como prompt da janela seguinte. Isso ajuda a coerência em áudio
curto, mas em reunião longa é um laço de realimentação: se o modelo escorrega uma vez,
ele lê o próprio erro como contexto e colapsa — repete a mesma frase ou despeja `[♫]`
até o fim do arquivo. Aconteceu numa reunião de 58 min: da metade em diante a
transcrição virou uma parede de `[♫]` e a ata saiu cobrindo só o primeiro tempo, apesar
de o áudio estar íntegro (nível constante de ~-20 dB do começo ao fim). Com `-mc 0` cada
janela é decodificada sozinha e o colapso não se propaga. O preço é menos consistência
em nomes próprios e pontuação entre janelas — barato perto de perder metade da reunião.

Não usamos `-sns` (suppress non-speech tokens) para isso: ele esconderia o `[♫]`, que é
só o sintoma visível. Sem `-mc 0`, o mesmo colapso voltaria como prosa repetida em
português — indistinguível de fala real e capaz de envenenar a ata silenciosamente.

### Ata (`internal/summarize`)
As instruções vão como argumento do `claude -p`; a transcrição vai pela entrada padrão
(stdin). Assim evitamos limite de tamanho de argumento. A saída (stdout) é a ata em Markdown.

## Prompt

O prompt de sistema resolve nesta ordem: `--prompt <path>` → `./prompts/ata_system.md`
→ cópia embutida no binário (`internal/summarize/default_prompt.md`). Isso deixa o binário
funcionar sozinho, mas permite iterar no prompt editando `prompts/ata_system.md` sem recompilar.

## Limitações conhecidas

- **Não identifica quem falou** (sem diarização). O prompt instrui o Claude a não inventar
  autores. Se um dia precisar de "quem disse o quê", dá pra encaixar uma etapa de diarização
  (ex.: `pyannote`) entre a captura e a transcrição.
- Qualidade da transcrição depende do modelo do Whisper (`small` < `medium` < `large-v3`).
- **Recuperação após crash é manual.** Os trechos já pausados ficam salvos em disco
  (`reuniao_*.partN.wav`, WAVs válidos), mas não há comando de recuperação: se o `ata`
  morrer no meio, junte os `.partN.wav` na mão (`ffmpeg -f concat -safe 0 -i lista.txt
  -c copy saida.wav`). Só o trecho em gravação no instante do crash pode sair incompleto.
