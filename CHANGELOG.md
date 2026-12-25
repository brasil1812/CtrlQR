# Changelog

Todas as mudanças relevantes do **CtrlQR** serão registradas neste arquivo.

O formato segue o padrão [Keep a Changelog](https://keepachangelog.com/pt-BR/1.1.0/) e o versionamento segue [Semantic Versioning](https://semver.org/lang/pt-BR/).

## [0.0.2] - 2026-12-25

### Adicionado
- Primeira versão funcional em **Go** (binário único portátil `ctrlqr.exe` sem CGO e sem dependências externas).
- Controle nativo de mouse e teclado no Windows via `user32.dll` (`SendInput`): movimento relativo, cliques (esquerdo, direito, meio, duplo), scroll, atalhos de apresentação/mídia e digitação Unicode completa (`KEYEVENTF_UNICODE`).
- Servidor HTTP + WebSocket local com porta aleatória efêmera, detecção inteligente de IP local (filtrando adaptadores virtuais) e QR Code tanto no terminal quanto no painel local `/setup` (`127.0.0.1`).
- Camada de segurança (`internal/security`): token criptográfico de 128 bits, trava de cliente único (Single-Session Lock), limite de conexões simultâneas, rate limit + ban temporário por IP, limites de payload (1 KB WS / 4 KB headers), timeouts anti-Slowloris e validação de `Origin`.
- Interface Web mobile embutida no executável (`go:embed`, 100% offline, tema AMOLED) com:
  - **Passador de Slides:** botão gigante de Próximo, Anterior, atalhos (`F5`, `Shift+F5`, `Esc`, Tela Preta `B`, Tela Branca `W`, Laser `Ctrl+L`), confirmação tátil real (ACK via WebSocket), cronômetro com alertas silenciosos por vibração e notas do apresentador.
  - **Touchpad:** envio otimizado de deltas em 60Hz (`requestAnimationFrame`), gestos de 1 e 2 dedos e controle de sensibilidade.
  - **Mídia & Teclado:** controles de mídia/volume/Alt+Tab e envio de texto/ditado por voz.
- Testes unitários da camada de segurança (`internal/security/guard_test.go`).

## [0.0.1] - 2026-12-25

### Adicionado
- Inicialização do repositório **CtrlQR**.
- Documentação inicial do conceito e arquitetura em `IDEA.md`:
  - Arquitetura zero-install no celular (navegador/PWA) + executável portátil no PC.
  - Estratégia de estabilidade local via WebSocket, deltas agrupados em 60Hz, Wake Lock e reconexão automática.
  - Modo de conexão direta sem roteador via Wi-Fi Direct / SoftAP (com fallback para rede Wi-Fi compartilhada).
  - Modelo de segurança contra ataques locais / DoS (bind exclusivo na interface, senha aleatória, trava de cliente único, limites de conexões/payload/timeout, porta aleatória, token criptográfico e kill switch).
  - Especificação detalhada dos modos de controle, incluindo **Passador de Slides** com confirmação tátil, cronômetro silencioso, atalhos de palco, laser virtual e notas.
- `README.md` e `.gitignore` iniciais.
