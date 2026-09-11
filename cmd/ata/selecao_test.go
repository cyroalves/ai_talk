package main

import (
	"reflect"
	"testing"
)

func modosFake(ret []int, chamado *bool) func(string, []string) []int {
	return func(string, []string) []int {
		if chamado != nil {
			*chamado = true
		}
		return ret
	}
}

func backendFake(ret int, chamado *bool) func(string, []string, int) int {
	return func(_ string, _ []string, _ int) int {
		if chamado != nil {
			*chamado = true
		}
		return ret
	}
}

func prefixos(sel selecao) []string {
	ps := make([]string, len(sel.saidas))
	for i, s := range sel.saidas {
		ps[i] = s.prefixo
	}
	return ps
}

func TestResolverSelecao(t *testing.T) {
	tests := []struct {
		nome                                   string
		modoFlag, promptFlag, backendFlag, env string
		escolherModos                          func(string, []string) []int
		escolherBackend                        func(string, []string, int) int
		wantErr                                bool
		wantPrefixos                           []string
		wantBackend                            string
	}{
		{
			nome: "sem TTY sem flags cai no padrão ata/claude",
			env:  "claude",
			wantPrefixos: []string{"ata"}, wantBackend: "claude",
		},
		{
			nome: "sem TTY, env ollama define o backend",
			env:  "ollama",
			wantPrefixos: []string{"ata"}, wantBackend: "ollama",
		},
		{
			nome:     "um modo",
			modoFlag: "spec", env: "claude",
			wantPrefixos: []string{"spec"}, wantBackend: "claude",
		},
		{
			nome:     "vários modos preservam a ordem",
			modoFlag: "requisitos,ata,spec", env: "claude",
			wantPrefixos: []string{"requisitos", "ata", "spec"}, wantBackend: "claude",
		},
		{
			nome:     "modos duplicados são deduplicados",
			modoFlag: "spec, spec ,SPEC", env: "claude", // case-insensitive + trim
			wantPrefixos: []string{"spec"}, wantBackend: "claude",
		},
		{
			nome:     "modo desconhecido é erro",
			modoFlag: "ata,planilha", env: "claude",
			wantErr: true,
		},
		{
			nome:     "--prompt vence e mantém prefixo ata (compat)",
			modoFlag: "spec", promptFlag: "meu.md", env: "claude",
			wantPrefixos: []string{"ata"}, wantBackend: "claude",
		},
		{
			nome:        "--backend ollama sobrepõe o env",
			backendFlag: "ollama", env: "claude",
			wantPrefixos: []string{"ata"}, wantBackend: "ollama",
		},
		{
			nome:        "--backend inválido é erro",
			backendFlag: "gpt", env: "claude",
			wantErr: true,
		},
		{
			nome:          "menu multi escolhe spec + requisitos, backend ollama",
			env:           "claude",
			escolherModos: modosFake([]int{1, 2}, nil),
			escolherBackend: backendFake(1, nil),
			wantPrefixos: []string{"spec", "requisitos"}, wantBackend: "ollama",
		},
		{
			nome:          "menu vazio cai na ata",
			env:           "claude",
			escolherModos: modosFake(nil, nil),
			escolherBackend: backendFake(0, nil),
			wantPrefixos: []string{"ata"}, wantBackend: "claude",
		},
	}

	for _, tt := range tests {
		t.Run(tt.nome, func(t *testing.T) {
			sel, err := resolverSelecao(tt.modoFlag, tt.promptFlag, tt.backendFlag, tt.env,
				tt.escolherModos, tt.escolherBackend)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("esperava erro, got nil (sel=%+v)", sel)
				}
				return
			}
			if err != nil {
				t.Fatalf("erro inesperado: %v", err)
			}
			if got := prefixos(sel); !reflect.DeepEqual(got, tt.wantPrefixos) {
				t.Errorf("prefixos = %v, quero %v", got, tt.wantPrefixos)
			}
			if sel.backend != tt.wantBackend {
				t.Errorf("backend = %q, quero %q", sel.backend, tt.wantBackend)
			}
		})
	}
}

func TestResolverSelecao_PromptPathDoModo(t *testing.T) {
	sel, err := resolverSelecao("spec,requisitos", "", "", "claude", nil, nil)
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if sel.saidas[0].promptPath != "prompts/spec_system.md" ||
		sel.saidas[1].promptPath != "prompts/requisitos_system.md" {
		t.Errorf("promptPaths = %q,%q", sel.saidas[0].promptPath, sel.saidas[1].promptPath)
	}
	// A ata usa promptPath vazio (fallback embutido do LoadPrompt).
	selAta, _ := resolverSelecao("ata", "", "", "claude", nil, nil)
	if selAta.saidas[0].promptPath != "" {
		t.Errorf("ata deveria ter promptPath vazio, got %q", selAta.saidas[0].promptPath)
	}
}

// Com --modo dado, o menu de tipos não deve ser chamado; só o de backend.
func TestResolverSelecao_MenuParcial(t *testing.T) {
	var modosChamado, backendChamado bool
	sel, err := resolverSelecao("spec", "", "", "claude",
		modosFake([]int{0}, &modosChamado), backendFake(1, &backendChamado))
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}
	if modosChamado {
		t.Error("menu de tipos não deveria ser chamado quando --modo é dado")
	}
	if !backendChamado {
		t.Error("menu de backend deveria ser chamado (sem --backend)")
	}
	if !reflect.DeepEqual(prefixos(sel), []string{"spec"}) || sel.backend != "ollama" {
		t.Errorf("sel = %+v", sel)
	}
}

func TestPlanejarSaidas(t *testing.T) {
	uma := []saida{{prefixo: "ata"}}
	duas := []saida{{prefixo: "ata"}, {prefixo: "spec"}}

	if paths, ig := planejarSaidas(uma, "custom.md", "T", "d"); !reflect.DeepEqual(paths, []string{"custom.md"}) || ig {
		t.Errorf("uma+ -o: paths=%v ignorado=%v", paths, ig)
	}
	if paths, ig := planejarSaidas(uma, "", "T", "d"); !reflect.DeepEqual(paths, []string{"d/ata_T.md"}) || ig {
		t.Errorf("uma sem -o: paths=%v ignorado=%v", paths, ig)
	}
	if paths, ig := planejarSaidas(duas, "custom.md", "T", "d"); !reflect.DeepEqual(paths, []string{"d/ata_T.md", "d/spec_T.md"}) || !ig {
		t.Errorf("duas+ -o: paths=%v ignorado=%v (esperava ignorado)", paths, ig)
	}
	if paths, ig := planejarSaidas(duas, "", "T", "d"); !reflect.DeepEqual(paths, []string{"d/ata_T.md", "d/spec_T.md"}) || ig {
		t.Errorf("duas sem -o: paths=%v ignorado=%v", paths, ig)
	}
}
