// Comando ata: grava uma reunião, transcreve local (Whisper) e gera a ata
// chamando o Claude Code em modo headless (claude -p). Tudo por subprocesso.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"ai_talk/internal/capture"
	"ai_talk/internal/config"
	"ai_talk/internal/importer"
	"ai_talk/internal/summarize"
	"ai_talk/internal/transcribe"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(1)
	}
	switch os.Args[1] {
	case "tudo":
		cmdTudo(os.Args[2:])
	case "importar":
		cmdImportar(os.Args[2:])
	case "gravar":
		cmdGravar(os.Args[2:])
	case "transcrever":
		cmdTranscrever(os.Args[2:])
	case "resumir":
		cmdResumir(os.Args[2:])
	case "-h", "--help", "help", "ajuda":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "comando desconhecido: %s\n\n", os.Args[1])
		usage()
		os.Exit(1)
	}
}

func cmdTudo(args []string) {
	fs := flag.NewFlagSet("tudo", flag.ExitOnError)
	out := fs.String("o", "", "arquivo .md de saída (só com um tipo; padrão: docs/outputs/<tipo>_<data>.md)")
	semMic := fs.Bool("sem-mic", false, "não capturar o microfone")
	semSis := fs.Bool("sem-sistema", false, "não capturar o áudio do sistema")
	promptPath := fs.String("prompt", "", "arquivo de prompt (ignora o --modo; padrão: ./prompts/ata_system.md ou embutido)")
	modoFlag := fs.String("modo", "", "tipos de saída, separados por vírgula: ata,spec,requisitos (num terminal, pergunta se omitido)")
	backendFlag := fs.String("backend", "", "backend da geração: claude | ollama (num terminal, pergunta se omitido)")
	claudeModel := fs.String("claude-modelo", config.Model(), "modelo do Claude (padrão: o do Claude Code)")
	keep := fs.Bool("manter-audio", false, "manter o WAV e o TXT intermediários (em tmp/)")
	fs.Parse(args)

	em, eb := menusInterativos()
	sel, err := resolverSelecao(*modoFlag, *promptPath, *backendFlag, config.Backend(), em, eb)
	if err != nil {
		fatal(err)
	}

	s := stamp()
	if err := os.MkdirAll(config.TmpDir(), 0o755); err != nil {
		fatal(err)
	}
	wav := filepath.Join(config.TmpDir(), fmt.Sprintf("reuniao_%s.wav", s))
	txt := filepath.Join(config.TmpDir(), fmt.Sprintf("transcricao_%s.txt", s))
	paths, ignoradoO := planejarSaidas(sel.saidas, *out, s, config.OutDir())
	if ignoradoO {
		fmt.Fprintf(os.Stderr, "ℹ️  -o ignorado (%d tipos): usando nomes por tipo.\n", len(sel.saidas))
	}

	if err := capture.Record(capture.Options{
		IncludeSystem: !*semSis, IncludeMic: !*semMic,
	}, wav); err != nil {
		if errors.Is(err, capture.ErrCancelado) {
			os.Exit(130)
		}
		fatal(err)
	}

	fmt.Fprintln(os.Stderr, "📝 Transcrevendo...")
	if err := transcribe.Transcribe(transcribe.Options{
		WavPath: wav, OutTxt: txt,
		Model: config.WhisperModel(), Lang: config.Lang(), Binary: config.WhisperBin(),
	}); err != nil {
		fatal(err)
	}

	gerarSaidas(txt, sel, *claudeModel, "", paths)
	if !*keep {
		os.Remove(wav)
		os.Remove(txt)
	}
}

// cmdImportar é o 'tudo' para uma gravação que já existe (ex.: .m4a do Gravador
// do iPhone): converte -> transcreve -> gera. O arquivo original não é tocado.
func cmdImportar(args []string) {
	fs := flag.NewFlagSet("importar", flag.ExitOnError)
	out := fs.String("o", "", "arquivo .md de saída (só com um tipo; padrão: docs/outputs/<tipo>_<data>.md)")
	dataFlag := fs.String("data", "", "data da reunião, DD/MM/AAAA (padrão: a dos metadados do áudio)")
	promptPath := fs.String("prompt", "", "arquivo de prompt (ignora o --modo)")
	modoFlag := fs.String("modo", "", "tipos de saída, separados por vírgula: ata,spec,requisitos (num terminal, pergunta se omitido)")
	backendFlag := fs.String("backend", "", "backend da geração: claude | ollama (num terminal, pergunta se omitido)")
	claudeModel := fs.String("claude-modelo", config.Model(), "modelo do Claude (padrão: o do Claude Code)")
	keep := fs.Bool("manter-audio", false, "manter o WAV convertido e o TXT (em tmp/)")
	fs.Parse(args)
	if fs.NArg() < 1 {
		fatal(fmt.Errorf("uso: ata importar <audio>"))
	}
	audio := fs.Arg(0)
	if fs.NArg() > 1 {
		fs.Parse(fs.Args()[1:]) // aceita flags depois do arquivo (ver cmdResumir)
	}
	if _, err := os.Stat(audio); err != nil {
		fatal(err) // antes dos menus
	}

	data := *dataFlag
	if data != "" {
		if _, err := time.Parse("02/01/2006", data); err != nil {
			fatal(fmt.Errorf("--data %q inválida (use DD/MM/AAAA)", data))
		}
	} else if t, ok := importer.DataGravacao(audio); ok {
		data = t.Format("02/01/2006")
		fmt.Fprintf(os.Stderr, "📅 Data da gravação: %s\n", data)
	} else {
		fmt.Fprintln(os.Stderr, "⚠️  O áudio não traz a data da gravação: usando a de hoje (corrija com --data DD/MM/AAAA).")
	}

	em, eb := menusInterativos()
	sel, err := resolverSelecao(*modoFlag, *promptPath, *backendFlag, config.Backend(), em, eb)
	if err != nil {
		fatal(err)
	}
	s := stamp()
	if err := os.MkdirAll(config.TmpDir(), 0o755); err != nil {
		fatal(err)
	}
	wav := filepath.Join(config.TmpDir(), fmt.Sprintf("importado_%s.wav", s))
	txt := filepath.Join(config.TmpDir(), fmt.Sprintf("transcricao_%s.txt", s))
	paths, ignoradoO := planejarSaidas(sel.saidas, *out, s, config.OutDir())
	if ignoradoO {
		fmt.Fprintf(os.Stderr, "ℹ️  -o ignorado (%d tipos): usando nomes por tipo.\n", len(sel.saidas))
	}

	fmt.Fprintf(os.Stderr, "🎧 Convertendo %s ...\n", audio)
	if err := importer.Converter(audio, wav); err != nil {
		fatal(err)
	}
	fmt.Fprintln(os.Stderr, "📝 Transcrevendo...")
	if err := transcribe.Transcribe(transcribe.Options{
		WavPath: wav, OutTxt: txt,
		Model: config.WhisperModel(), Lang: config.Lang(), Binary: config.WhisperBin(),
	}); err != nil {
		fatal(err)
	}
	gerarSaidas(txt, sel, *claudeModel, data, paths)
	if !*keep {
		os.Remove(wav)
		os.Remove(txt)
	}
}

func cmdGravar(args []string) {
	fs := flag.NewFlagSet("gravar", flag.ExitOnError)
	out := fs.String("o", "", "arquivo WAV de saída (padrão: tmp/reuniao_<data>.wav)")
	semMic := fs.Bool("sem-mic", false, "não capturar o microfone")
	semSis := fs.Bool("sem-sistema", false, "não capturar o áudio do sistema")
	fs.Parse(args)

	if *out == "" {
		*out = filepath.Join(config.TmpDir(), fmt.Sprintf("reuniao_%s.wav", stamp()))
	} else if filepath.Ext(*out) == "" {
		*out += ".wav" // sem extensão o ffmpeg não sabe o formato
	}
	if err := os.MkdirAll(filepath.Dir(*out), 0o755); err != nil {
		fatal(err)
	}
	if err := capture.Record(capture.Options{
		IncludeSystem: !*semSis, IncludeMic: !*semMic,
	}, *out); err != nil {
		if errors.Is(err, capture.ErrCancelado) {
			os.Exit(130)
		}
		fatal(err)
	}
	fmt.Fprintf(os.Stderr, "✅ Áudio salvo: %s\n", *out)
}

func cmdTranscrever(args []string) {
	fs := flag.NewFlagSet("transcrever", flag.ExitOnError)
	out := fs.String("o", "", "arquivo .txt de saída (padrão: <audio>.txt)")
	modelo := fs.String("modelo", config.WhisperModel(), "caminho do modelo Whisper")
	fs.Parse(args)
	if fs.NArg() < 1 {
		fatal(fmt.Errorf("uso: ata transcrever <audio>"))
	}
	wav := fs.Arg(0)
	if fs.NArg() > 1 {
		fs.Parse(fs.Args()[1:]) // aceita flags depois do arquivo (ver cmdResumir)
	}
	if *out == "" {
		*out = strings.TrimSuffix(wav, filepath.Ext(wav)) + ".txt"
	}
	entrada := wav
	if !importer.EhWav(wav) {
		if err := os.MkdirAll(config.TmpDir(), 0o755); err != nil {
			fatal(err)
		}
		wav = filepath.Join(config.TmpDir(), fmt.Sprintf("importado_%s.wav", stamp()))
		fmt.Fprintf(os.Stderr, "🎧 Convertendo %s ...\n", entrada)
		if err := importer.Converter(entrada, wav); err != nil {
			fatal(err)
		}
	}
	fmt.Fprintf(os.Stderr, "📝 Transcrevendo %s ...\n", entrada)
	if err := transcribe.Transcribe(transcribe.Options{
		WavPath: wav, OutTxt: *out,
		Model: *modelo, Lang: config.Lang(), Binary: config.WhisperBin(),
	}); err != nil {
		fatal(err)
	}
	if wav != entrada {
		os.Remove(wav) // só o convertido; o original fica
	}
	fmt.Fprintf(os.Stderr, "✅ Transcrição: %s\n", *out)
}

func cmdResumir(args []string) {
	fs := flag.NewFlagSet("resumir", flag.ExitOnError)
	out := fs.String("o", "", "arquivo .md de saída (só com um tipo; padrão: docs/outputs/<tipo>_<data>.md)")
	promptPath := fs.String("prompt", "", "arquivo de prompt (ignora o --modo)")
	modoFlag := fs.String("modo", "", "tipos de saída, separados por vírgula: ata,spec,requisitos (num terminal, pergunta se omitido)")
	backendFlag := fs.String("backend", "", "backend da geração: claude | ollama (num terminal, pergunta se omitido)")
	claudeModel := fs.String("claude-modelo", config.Model(), "modelo do Claude")
	fs.Parse(args)
	if fs.NArg() < 1 {
		fatal(fmt.Errorf("uso: ata resumir <transcricao.txt>"))
	}
	txt := fs.Arg(0)
	// O flag do Go para de parsear no primeiro posicional; aceite também a forma
	// documentada "ata resumir arquivo.txt -o saida.md" re-parseando o resto.
	if fs.NArg() > 1 {
		fs.Parse(fs.Args()[1:])
	}
	em, eb := menusInterativos()
	sel, err := resolverSelecao(*modoFlag, *promptPath, *backendFlag, config.Backend(), em, eb)
	if err != nil {
		fatal(err)
	}
	paths, ignoradoO := planejarSaidas(sel.saidas, *out, stamp(), config.OutDir())
	if ignoradoO {
		fmt.Fprintf(os.Stderr, "ℹ️  -o ignorado (%d tipos): usando nomes por tipo.\n", len(sel.saidas))
	}
	gerarSaidas(txt, sel, *claudeModel, "", paths)
}

// gerarSaidas lê a transcrição uma vez e gera cada documento selecionado (um
// por tipo) com o backend escolhido, escrevendo em paths[i]. paths tem o mesmo
// tamanho de sel.saidas (garantido por planejarSaidas). data é a da reunião
// (DD/MM/AAAA); vazia = hoje.
func gerarSaidas(txtPath string, sel selecao, claudeModel, data string, paths []string) {
	b, err := os.ReadFile(txtPath)
	if err != nil {
		fatal(err)
	}
	backendMsg := "Claude"
	if sel.backend == "ollama" {
		backendMsg = fmt.Sprintf("Ollama (%s, local)", config.OllamaModel())
	}
	for i, s := range sel.saidas {
		prompt, err := summarize.LoadPrompt(s.promptPath)
		if err != nil {
			fatal(err)
		}
		fmt.Fprintf(os.Stderr, "🤖 Gerando %s com o %s...\n", s.rotulo, backendMsg)
		doc, err := summarize.Summarize(summarize.Options{
			Transcript: string(b), Prompt: prompt, Date: data,
			Backend:   sel.backend,
			ClaudeBin: config.ClaudeBin(), Model: claudeModel,
			OllamaURL: config.OllamaURL(), OllamaModel: config.OllamaModel(),
			OllamaNumCtx: config.OllamaNumCtx(),
		})
		if err != nil {
			fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(paths[i]), 0o755); err != nil {
			fatal(err)
		}
		if err := os.WriteFile(paths[i], []byte(doc), 0o644); err != nil {
			fatal(err)
		}
		fmt.Fprintf(os.Stderr, "✅ %s: %s\n", s.rotulo, paths[i])
	}
}

func stamp() string { return time.Now().Format("2006-01-02_15-04") }

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "❌ %v\n", err)
	os.Exit(1)
}

func usage() {
	fmt.Print(`ata — grava reunião, transcreve local e gera a ata com o Claude

Uso:
  ata tudo                        grava -> transcreve -> gera ata
  ata importar <audio>            áudio pronto (ex.: .m4a do iPhone) -> transcreve -> gera ata
  ata gravar [flags]              só grava o áudio (sistema + microfone)
  ata transcrever <audio>         só transcreve um áudio existente (wav, m4a, mp3...)
  ata resumir <transcricao.txt>   só gera a ata a partir de um texto

Durante a gravação (num terminal):
  p  pausar     c  continuar     f  finalizar (Ctrl+C também)     x  descartar
  (fora de um terminal, ex.: pipe, grava direto e encerra com Ctrl+C)

Flags de 'tudo' e 'gravar':
  -o <arquivo>          caminho de saída
  --sem-mic             não captura o microfone
  --sem-sistema         não captura o áudio do sistema

Flags de 'tudo', 'importar', 'resumir':
  --modo <tipos>        um ou mais, separados por vírgula: ata,spec,requisitos
                        (gera um arquivo por tipo; num terminal, pergunta se omitido)
  --backend <nome>      geração: claude | ollama
                        (num terminal, um menu pergunta se omitido)
  --prompt <path>       arquivo de prompt específico (ignora o --modo)
  --claude-modelo <id>  modelo do Claude (padrão: o configurado no Claude Code)
  --manter-audio        (só 'tudo' e 'importar') mantém o WAV e o TXT intermediários
  --data <DD/MM/AAAA>   (só 'importar') data da reunião (padrão: metadados do áudio)

Num terminal, 'tudo', 'importar' e 'resumir' mostram um menu para escolher os tipos de saída
(pode marcar vários) e o backend. Passar --modo/--backend (ou --prompt) pula a
pergunta correspondente; fora de um terminal (pipe/CI) não há menu — use as flags.
Com vários tipos, cada saída vira docs/outputs/<tipo>_<data>.md e o -o é ignorado.

Pastas (sem -o): saídas finais em docs/outputs/, intermediários (WAV/TXT) em tmp/.
Mude com AI_TALK_OUT_DIR e AI_TALK_TMP_DIR.

Flags de 'transcrever':
  --modelo <path>       modelo Whisper (padrão: $AI_TALK_WHISPER_MODEL)

Backend da ata (env vars):
  AI_TALK_BACKEND=ollama          gera a ata com LLM local (padrão: claude)
  AI_TALK_OLLAMA_MODEL=gemma3:12b modelo local
  AI_TALK_OLLAMA_NUM_CTX=24576    janela de contexto (reuniões longas: aumente)

Variáveis de ambiente e detalhes: veja docs/uso.md
`)
}
