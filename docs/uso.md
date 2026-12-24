# Uso

O comando é o `ata`. Fluxo normal: **`ata tudo`**.

## Comandos

### `ata tudo` — o fluxo completo
Grava, transcreve e gera a ata de uma vez.

```bash
./ata tudo
# 🎙️  grava... (fale / deixe a reunião rolar)
# [f]     -> finaliza a gravação
# 📝 transcreve  ->  🤖 gera a ata  ->  ✅ docs/outputs/ata_2026-07-02_20-16.md
```

Por padrão captura **você + as pessoas** (microfone + áudio do sistema misturados) e
apaga os arquivos intermediários (WAV/TXT) no fim.

**Pastas:** as saídas finais (`.md`) vão para `docs/outputs/` e os intermediários
(WAV/TXT) para `tmp/` — as duas são criadas automaticamente e podem ser mudadas via
`AI_TALK_OUT_DIR` / `AI_TALK_TMP_DIR`. Um `-o` explícito é respeitado como veio.

#### Controles durante a gravação

Num terminal, a gravação é interativa — uma tecla, sem Enter:

| Tecla | Ação |
|---|---|
| `p` | pausa (fecha o trecho atual) |
| `c` | continua (abre um novo trecho) |
| `f` | finaliza e segue para transcrição + ata |
| `Ctrl+C` | também finaliza e salva |
| `x` | descarta tudo (pede confirmação) — não gera ata |

A linha de status mostra o estado, o tempo já gravado (o relógio para na pausa) e um
**waveform ao vivo** do áudio captado (mic + sistema mixados), rolando da direita:

    ●  gravando  02:15   ▂▃▅▇█▆▄▂▁▁▂▄▆█▇▅▃▂▁▂▄▅
    ⏸  pausado   02:15

O waveform é só visual: um segundo leitor das mesmas fontes, independente da gravação —
se ele falhar, o áudio gravado não é afetado. Na pausa some (nada está sendo captado).

Fora de um terminal (pipe/CI), onde não há teclado, a gravação é um trecho único
encerrado por `Ctrl+C` (sem waveform).

Flags úteis:
```bash
./ata tudo -o ata_reuniao_x.md      # nome do arquivo
./ata tudo --sem-mic                # só o áudio do sistema (só as pessoas)
./ata tudo --sem-sistema            # só o seu microfone
./ata tudo --manter-audio           # mantém o WAV e o TXT (em tmp/)
./ata tudo --modo spec              # um tipo de saída
./ata tudo --modo ata,spec          # vários tipos de uma vez (um arquivo por tipo)
./ata tudo --backend ollama         # LLM local em vez do Claude
./ata tudo --prompt meu_prompt.md   # usa um prompt específico (ignora --modo)
```

### `ata importar` — gravação feita fora do ata (iPhone etc.)

Para reuniões gravadas no celular. No Gravador do iPhone, compartilhe a gravação, traga
o `.m4a` para o computador e:

```bash
./ata importar "Reunião cliente.m4a"
./ata importar reuniao.m4a --modo ata,spec      # mesmas flags de saída do 'tudo'
./ata importar reuniao.m4a --data 02/07/2026    # força a data da reunião
```

Converte com o ffmpeg, transcreve localmente e gera a ata. Aceita qualquer formato que
seu ffmpeg decodifique (m4a, mp3, ogg...). O arquivo original não é alterado.

A data da ata vem dos metadados do áudio (`creation_time`); sem eles, usa a de hoje e
avisa. O idioma segue `AI_TALK_LANG` (padrão `pt`): para uma reunião em inglês, use
`AI_TALK_LANG=en ./ata importar ...`.

### Menu interativo (tipos de saída + backend)

Num terminal, `ata tudo`, `ata importar` e `ata resumir` mostram um menu rápido antes de começar,
para escolher **o que gerar** (um ou vários) e **com qual backend** — Enter aceita o
padrão:

```
Tipos de saída (separe por vírgula p/ escolher vários):
    1) Ata de reunião
    2) Spec (spec-driven development)
    3) Levantamento de requisitos
Escolha [1]: 1,2
Backend da geração:
  → 1) Claude — melhor qualidade, usa sua assinatura
    2) Local via Ollama — grátis, offline
Escolha [1]:
```

Escolhendo mais de um tipo, o `ata` grava e transcreve **uma vez** e gera um arquivo por
tipo em `docs/outputs/` (`ata_…md`, `spec_…md`, `requisitos_…md`). Com vários tipos o
`-o` é ignorado (cada saída usa o nome por tipo).

Passar `--modo`/`--backend` (ou `--prompt`) pula a pergunta correspondente. Fora de um
terminal (pipe/CI) não há menu: use as flags e as variáveis de ambiente.

### Comandos separados (rodar por etapas)

```bash
./ata gravar                            # só grava -> tmp/reuniao_<data>.wav ([f]/Ctrl+C finaliza, [x] descarta)
./ata transcrever tmp/reuniao_X.wav     # gera o .txt ao lado do áudio (aceita m4a, mp3...)
./ata resumir tmp/reuniao_X.txt         # gera a ata em docs/outputs/ a partir do texto
```

Útil para reprocessar uma ata (ex.: depois de ajustar o prompt) sem regravar:
```bash
./ata resumir tmp/transcricao_X.txt
```

**Se a transcrição vier truncada ou repetitiva.** O `transcrever` já passa `-mc 0` ao
whisper-cli exatamente para evitar isso (veja o porquê em
[arquitetura.md](arquitetura.md#transcrição-internaltranscribe)). Se ainda assim uma
reunião longa sair com blocos de `[♫]` ou com a mesma frase repetida, confira nesta
ordem — e sempre olhe o `.txt` inteiro antes de gerar a ata, porque a ata sai bem
escrita mesmo sobre meia transcrição:

```bash
# 1. o áudio está bom? nível médio saudável fica em torno de -20 dB, constante
for i in 0 15 30 45; do
  ffmpeg -hide_banner -nostats -ss ${i}:00 -t 240 -i tmp/reuniao_X.wav \
    -af volumedetect -f null - 2>&1 | grep -oE 'mean_volume: [-0-9.]+ dB'
done

# 2. onde a transcrição parou? rode com timestamps e cheque o último segmento
whisper-cli -m ~/.local/share/ai_talk/models/ggml-medium.bin \
  -f tmp/reuniao_X.wav -l pt -mc 0 -osrt -of /tmp/conferir
tail -4 /tmp/conferir.srt      # o tempo final tem que bater com a duração do WAV
```

Se o áudio estiver bom e o colapso persistir, o próximo passo é o modelo maior
(`AI_TALK_WHISPER_MODEL=...ggml-large-v3.bin`), não mexer nos thresholds.

## Prompts (tipos de saída)

Cada tipo de saída tem seu prompt em `prompts/`, todos com a mesma seção
"Contexto da empresa" — que você preenche com o vocabulário do seu negócio — e o mesmo
enquadramento da transcrição:

| `--modo` | Prompt lido | O que gera |
|---|---|---|
| `ata` (padrão) | `prompts/ata_system.md`, ou o embutido no binário | Ata: resumo executivo, decisões, ações, pendências |
| `spec` | `prompts/spec_system.md` | Spec (spec-driven development): problema, escopo, requisitos, critérios de aceite |
| `requisitos` | `prompts/requisitos_system.md` | Levantamento de requisitos: RF/RNF, regras de negócio, restrições, questões em aberto |

`prompts/` é gitignorado de propósito: é onde fica a calibragem com o contexto da sua
empresa. Exemplos neutros para copiar e editar estão em
[`prompts/exemplos/`](../prompts/exemplos/) — só a ata funciona sem arquivo, via prompt
embutido. Editar qualquer um deles não exige recompilar: o `ata` lê do disco a cada execução.

Para testar um prompt fora dessa lista sem mexer nos padrões: `--prompt caminho/do/prompt.md`
(a saída sai como `docs/outputs/ata_…md`).

## Backend da ata: Claude (padrão) ou LLM local

A etapa final (transcrição → ata) tem dois backends, escolhidos por `AI_TALK_BACKEND`:

- **`claude`** (padrão) — usa o Claude Code headless. Melhor qualidade.
- **`ollama`** — usa um LLM local via Ollama. Grátis e 100% offline.

```bash
AI_TALK_BACKEND=ollama ./ata tudo
AI_TALK_BACKEND=ollama ./ata resumir transcricao.txt
```

Instalação do Ollama e do modelo: veja [setup.md](setup.md).

**Reuniões longas:** se aparecer o erro `transcrição grande demais para num_ctx=...`,
aumente a janela de contexto (custa mais memória, mas não corta a reunião):

```bash
AI_TALK_BACKEND=ollama AI_TALK_OLLAMA_NUM_CTX=32768 ./ata resumir transcricao.txt
```

## Variáveis de ambiente

| Variável | O que faz | Padrão |
|---|---|---|
| `AI_TALK_WHISPER_MODEL` | caminho do modelo GGML | `~/.local/share/ai_talk/models/ggml-medium.bin` |
| `AI_TALK_WHISPER_BIN` | executável do whisper.cpp | `whisper-cli` |
| `AI_TALK_CLAUDE_BIN` | executável do Claude Code | `claude` |
| `AI_TALK_LANG` | idioma da transcrição | `pt` |
| `AI_TALK_MODEL` | modelo do Claude | (o do Claude Code) |
| `AI_TALK_DATA` | pasta de dados/modelos | `~/.local/share/ai_talk` |
| `AI_TALK_OUT_DIR` | pasta das saídas finais (.md) | `docs/outputs` |
| `AI_TALK_TMP_DIR` | pasta dos intermediários (WAV/TXT) | `tmp` |
| `AI_TALK_BACKEND` | quem gera a ata: `claude` ou `ollama` | `claude` |
| `AI_TALK_OLLAMA_URL` | endpoint do Ollama | `http://localhost:11434` |
| `AI_TALK_OLLAMA_MODEL` | modelo local da ata | `gemma3:12b` |
| `AI_TALK_OLLAMA_NUM_CTX` | janela de contexto do Ollama | `24576` |

Exemplo (usar o modelo grande só nesta chamada):
```bash
AI_TALK_WHISPER_MODEL=~/.local/share/ai_talk/models/ggml-large-v3.bin ./ata tudo
```
