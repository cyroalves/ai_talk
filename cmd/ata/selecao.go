package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// modo é um tipo de saída selecionável: escolhe qual prompt de sistema usar e o
// prefixo do arquivo gerado. promptPath vazio deixa o LoadPrompt resolver o
// padrão (prompts/ata_system.md -> embutido), preservando o fallback da ata.
type modo struct {
	chave      string
	rotulo     string
	promptPath string
	prefixo    string
}

var modos = []modo{
	{chave: "ata", rotulo: "Ata de reunião", promptPath: "", prefixo: "ata"},
	{chave: "spec", rotulo: "Spec (spec-driven development)", promptPath: "prompts/spec_system.md", prefixo: "spec"},
	{chave: "requisitos", rotulo: "Levantamento de requisitos", promptPath: "prompts/requisitos_system.md", prefixo: "requisitos"},
}

var backends = []struct{ chave, rotulo string }{
	{"claude", "Claude — melhor qualidade, usa sua assinatura"},
	{"ollama", "Local via Ollama — grátis, offline"},
}

// saida é um documento a gerar: qual prompt, qual prefixo de arquivo, e o rótulo
// amigável para as mensagens.
type saida struct {
	promptPath string
	prefixo    string
	rotulo     string
}

// selecao é o resultado da escolha: uma ou mais saídas (geradas da mesma
// transcrição) e um único backend para todas.
type selecao struct {
	saidas  []saida
	backend string
}

// resolverSelecao aplica a precedência (flag explícita > menu interativo >
// padrão) para os tipos de saída e o backend. É pura: os menus entram via
// callbacks, nil fora de um terminal (aí não pergunta, cai no padrão/env).
//   - escolherModos: multi-seleção; recebe (título, opções) e devolve os índices.
//   - escolherBackend: seleção única; recebe (título, opções, índice padrão).
func resolverSelecao(modoFlag, promptFlag, backendFlag, envBackend string,
	escolherModos func(titulo string, opcoes []string) []int,
	escolherBackend func(titulo string, opcoes []string, padrao int) int,
) (selecao, error) {
	var sel selecao

	// --- tipos de saída ---
	switch {
	case promptFlag != "":
		// Caminho explícito: uma saída só, prefixo "ata" (mantém a compat).
		sel.saidas = []saida{{promptPath: promptFlag, prefixo: "ata", rotulo: "prompt personalizado"}}
	case modoFlag != "":
		ss, err := modosDeFlag(modoFlag)
		if err != nil {
			return sel, err
		}
		sel.saidas = ss
	case escolherModos != nil:
		idx := escolherModos("Tipos de saída (separe por vírgula p/ escolher vários):", rotulosModos())
		sel.saidas = saidasDeIndices(idx)
	default:
		sel.saidas = []saida{saidaDeModo(modos[0])} // ata
	}
	if len(sel.saidas) == 0 {
		sel.saidas = []saida{saidaDeModo(modos[0])}
	}

	// --- backend (único para todas as saídas) ---
	switch {
	case backendFlag != "":
		if !backendValido(backendFlag) {
			return sel, fmt.Errorf("backend desconhecido %q (use: claude, ollama)", backendFlag)
		}
		sel.backend = backendFlag
	case escolherBackend != nil:
		i := escolherBackend("Backend da geração:", rotulosBackends(), indiceBackend(envBackend))
		sel.backend = backends[i].chave
	default:
		sel.backend = envBackend
	}
	if sel.backend == "" {
		sel.backend = "claude"
	}
	return sel, nil
}

func saidaDeModo(m modo) saida {
	return saida{promptPath: m.promptPath, prefixo: m.prefixo, rotulo: m.rotulo}
}

// modosDeFlag parseia "ata,spec" numa lista de saídas, sem duplicar e na ordem
// dada. Erra se algum token não for um modo conhecido.
func modosDeFlag(flagVal string) ([]saida, error) {
	var ss []saida
	visto := map[string]bool{}
	for _, tok := range strings.Split(flagVal, ",") {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		m, ok := acharModo(tok)
		if !ok {
			return nil, fmt.Errorf("modo desconhecido %q (use: %s)", tok, chavesModos())
		}
		if visto[m.chave] {
			continue
		}
		visto[m.chave] = true
		ss = append(ss, saidaDeModo(m))
	}
	if len(ss) == 0 {
		return nil, fmt.Errorf("nenhum modo válido em %q (use: %s)", flagVal, chavesModos())
	}
	return ss, nil
}

// saidasDeIndices converte índices do menu em saídas, sem duplicar; vazio -> ata.
func saidasDeIndices(idx []int) []saida {
	var ss []saida
	visto := map[int]bool{}
	for _, i := range idx {
		if i < 0 || i >= len(modos) || visto[i] {
			continue
		}
		visto[i] = true
		ss = append(ss, saidaDeModo(modos[i]))
	}
	if len(ss) == 0 {
		ss = []saida{saidaDeModo(modos[0])}
	}
	return ss
}

// planejarSaidas devolve o caminho de arquivo de cada saída. Com uma única saída
// e -o informado, usa-o como veio (o usuário manda no caminho); sem -o, cada uma
// vira <dir>/<prefixo>_<stamp>.md. Com várias saídas, -o é ignorado (ignoradoO=true).
func planejarSaidas(saidas []saida, out, stamp, dir string) (paths []string, ignoradoO bool) {
	if out != "" && len(saidas) == 1 {
		return []string{out}, false
	}
	paths = make([]string, len(saidas))
	for i, s := range saidas {
		paths[i] = filepath.Join(dir, fmt.Sprintf("%s_%s.md", s.prefixo, stamp))
	}
	return paths, out != "" // -o dado mas há várias saídas
}

func acharModo(chave string) (modo, bool) {
	chave = strings.ToLower(strings.TrimSpace(chave))
	for _, m := range modos {
		if m.chave == chave {
			return m, true
		}
	}
	return modo{}, false
}

func chavesModos() string {
	cs := make([]string, len(modos))
	for i, m := range modos {
		cs[i] = m.chave
	}
	return strings.Join(cs, ", ")
}

func rotulosModos() []string {
	rs := make([]string, len(modos))
	for i, m := range modos {
		rs[i] = m.rotulo
	}
	return rs
}

func rotulosBackends() []string {
	rs := make([]string, len(backends))
	for i, b := range backends {
		rs[i] = b.rotulo
	}
	return rs
}

func backendValido(chave string) bool {
	for _, b := range backends {
		if b.chave == chave {
			return true
		}
	}
	return false
}

// indiceBackend devolve o índice do backend (para destacá-lo como padrão no
// menu); 0 (claude) se não reconhecer.
func indiceBackend(chave string) int {
	for i, b := range backends {
		if b.chave == chave {
			return i
		}
	}
	return 0
}

// escolherModosTerminal desenha o menu de tipos e lê uma linha com um ou mais
// números separados por vírgula (ex.: "1,3"). Enter vazio -> só a ata. Lê byte a
// byte até o '\n' (sem read-ahead) para não engolir bytes que a gravação
// interativa (cbreak) vai ler logo depois.
func escolherModosTerminal(titulo string, opcoes []string) []int {
	fmt.Fprintln(os.Stderr, titulo)
	for i, o := range opcoes {
		fmt.Fprintf(os.Stderr, "    %d) %s\n", i+1, o)
	}
	fmt.Fprint(os.Stderr, "Escolha [1]: ")

	linha := lerLinha()
	if linha == "" {
		return []int{0}
	}
	var idx []int
	for _, tok := range strings.Split(linha, ",") {
		tok = strings.TrimSpace(tok)
		if tok == "" {
			continue
		}
		n, err := strconv.Atoi(tok)
		if err != nil || n < 1 || n > len(opcoes) {
			fmt.Fprintf(os.Stderr, "  (ignorando opção inválida %q)\n", tok)
			continue
		}
		idx = append(idx, n-1)
	}
	if len(idx) == 0 {
		return []int{0}
	}
	return idx
}

// escolherBackendTerminal desenha um menu numerado de seleção única em stderr e
// lê uma linha do stdin. Enter vazio aceita o padrão.
func escolherBackendTerminal(titulo string, opcoes []string, padrao int) int {
	fmt.Fprintln(os.Stderr, titulo)
	for i, o := range opcoes {
		marca := " "
		if i == padrao {
			marca = "→"
		}
		fmt.Fprintf(os.Stderr, "  %s %d) %s\n", marca, i+1, o)
	}
	fmt.Fprintf(os.Stderr, "Escolha [%d]: ", padrao+1)

	linha := lerLinha()
	if linha == "" {
		return padrao
	}
	n, err := strconv.Atoi(linha)
	if err != nil || n < 1 || n > len(opcoes) {
		fmt.Fprintf(os.Stderr, "  (opção inválida — usando %d)\n", padrao+1)
		return padrao
	}
	return n - 1
}

func lerLinha() string {
	var b []byte
	buf := make([]byte, 1)
	for {
		n, err := os.Stdin.Read(buf)
		if n > 0 {
			if buf[0] == '\n' {
				break
			}
			if buf[0] != '\r' {
				b = append(b, buf[0])
			}
		}
		if err != nil {
			break
		}
	}
	return strings.TrimSpace(string(b))
}

// stdinIsTTY espelha capture.stdinIsTTY: o menu deve aparecer exatamente quando
// a gravação entra no modo interativo, nunca de forma divergente.
func stdinIsTTY() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// menusInterativos devolve os callbacks de menu quando há terminal, ou (nil, nil)
// (sem TTY não há menu — a seleção cai nas flags/env).
func menusInterativos() (func(string, []string) []int, func(string, []string, int) int) {
	if stdinIsTTY() {
		return escolherModosTerminal, escolherBackendTerminal
	}
	return nil, nil
}
