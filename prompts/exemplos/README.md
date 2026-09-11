# Prompts de exemplo

O `ata` procura os prompts nestes caminhos, relativos ao diretório de onde você
roda o binário:

| `--modo` | Arquivo lido | Se não existir |
|---|---|---|
| `ata` (padrão) | `prompts/ata_system.md` | usa o prompt embutido no binário |
| `spec` | `prompts/spec_system.md` | erro — precisa do arquivo |
| `requisitos` | `prompts/requisitos_system.md` | erro — precisa do arquivo |

Os arquivos em `prompts/` são gitignorados de propósito: é onde você calibra o
prompt com o vocabulário da sua empresa, e isso normalmente não deve ir para um
repositório público. Estes exemplos aqui são a versão neutra, para copiar e editar:

```bash
cp prompts/exemplos/spec.md        prompts/spec_system.md
cp prompts/exemplos/requisitos.md  prompts/requisitos_system.md

# a ata já tem padrão embutido; só copie se quiser customizar
cp internal/summarize/default_prompt.md prompts/ata_system.md
```

Editar qualquer um deles **não exige recompilar** — o binário lê do disco a cada execução.

A seção "Contexto da empresa" é a que mais muda a qualidade da saída: é ela que
ensina o modelo a separar o que importa do ruído e a não confundir jargão interno
com termo técnico.
