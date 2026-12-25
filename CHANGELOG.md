# Changelog

Todas as mudanças relevantes do **CtrlQR** serão registradas neste arquivo.

O formato segue o padrão [Keep a Changelog](https://keepachangelog.com/pt-BR/1.1.0/) e o versionamento segue [Semantic Versioning](https://semver.org/lang/pt-BR/).

## [0.0.10] - 2026-12-25

### Alterado
- **Atualização da logo oficial (`Images/Logo_CrtlQR.png`):** regenerados `web/logo.png` (256x256), `web/icon.ico` (16/32/48/256px) e `cmd/ctrlqr/rsrc_windows_amd64.syso` com a nova logo QR pixel-art "Ctrl QR" no executável, na bandeja do Windows, na janela do PC e no controle mobile.

## [0.0.9] - 2026-12-25

### Corrigido e Blindado (Auditoria de Segurança, Estabilidade e QA)
- **Prevenção de botão preso (`Drag Lock`):** `input.ReleaseAll()` rastreia e libera automaticamente qualquer botão do mouse segurado ao desconectar o WebSocket, resetar sessão, congelar o controle (`Power`), receber `touchcancel` ou encerrar o app.
- **Upgrade WebSocket atômico:** `Guard.AuthenticateAndAcquireWS` valida token, banimento, trava de cliente único e limite de conexões sob um único mutex (elimina race condition no pareamento simultâneo).
- **Validação estrita de URLs (`ValidateSafeURL`) e `Origin` (`CheckOrigin`):** rejeita caracteres de controle, espaços, aspas, crases, barras invertidas e esquemas perigosos (`javascript:`, `file:`, `ms-msdt:`); exige esquema `http`/`https` e comparação case-insensitive de `Host`.
- **Proteção contra vazamento de memória e exaustão TCP:** limite máximo de IPs rastreados (`maxTrackedIPs = 256`) com limpeza de entradas ociosas + `limitListener` (máx. 24 conexões TCP simultâneas por listener) para barrar floods de HTTP keep-alive.
- **Instância única no Windows (`internal/singleinstance`):** mutex nomeado (`Local\CtrlQR_SingleInstance_Mutex`) impede abrir duas instâncias em conflito no Wi-Fi Direct e na bandeja.
- **Limpeza real de arquivos temporários (`internal/appwin`):** retry com backoff ao apagar o perfil temporário do Edge/Chrome + faxina de pastas órfãs antigas no `%TEMP%`.
- **Alinhamento Win32 e Unicode:** asserções em tempo de compilação garantindo exatamente 40 bytes em `INPUT` (`amd64`) e filtragem de caracteres de controle em `TypeText`.
- **Filtro LAN ampliado (`internal/netutil`):** ignora também WireGuard, NordLynx, OpenVPN, Proton, Mullvad, Radmin e adaptadores Wi-Fi Direct.
- **Resiliência mobile (Android/iOS):** cancelamento automático de Power hold, D-Pad repeat e Drag Lock em `visibilitychange`/`blur`/`touchcancel`, clamping de `pendingDX`/`pendingDY`, `overscroll-behavior: none` e proteção `try/catch` em `navigator.vibrate`.
- **Redação de token nos logs** + suíte de testes unitários, concorrência e fuzzing (`FuzzParseBinaryFrame`, `FuzzValidateSafeURL`).

## [0.0.8] - 2026-12-25

### Otimizado
- **Redução drástica de lag no Trackpad:**
  - Protocolo binário compacto de **5 bytes** (`[0x01, dx_hi, dx_lo, dy_hi, dy_lo]`) para movimento do cursor e **3 bytes** (`[0x02, dy_hi, dy_lo]`) para scroll via WebSocket (`BinaryMessage`), eliminando parsing JSON e alocações por frame no servidor Go.
  - **Controle de fila (Backpressure coalescing via `ws.bufferedAmount`):** se o Wi-Fi do celular oscilar, os movimentos continuam se somando em vez de empilhar dezenas de pacotes atrasados.
  - **Envio imediato com cadência de 8ms (~125Hz):** reduz a latência de resposta em comparação à espera fixa do `requestAnimationFrame`.
  - **Curva suave de aceleração (Precision Touchpad):** movimentos lentos continuam precisos e movimentos rápidos cruzam a tela sem esforço.
  - Atualização de `SetReadDeadline` no servidor reduzida de 60x/s para 1x a cada 5s (menos syscalls por segundo).

## [0.0.7] - 2026-12-25

### Adicionado
- **Logo oficial do CtrlQR (`images/Logo_CrtlQR.jpeg`):**
  - Gerados automaticamente `web/logo.png` (256x256) e `web/icon.ico` (16/32/48/256px) com enquadramento centralizado.
  - Ícone embutido no próprio executável `ctrlqr.exe` (`cmd/ctrlqr/rsrc_windows_amd64.syso`) para aparecer no Windows Explorer e na barra de tarefas.
  - Ícone personalizado na **Bandeja do Windows (System Tray)** carregado via `LoadImageW`.
  - Logo e favicon exibidos na janela própria do PC (`/setup`) e no topo do controle remoto mobile (`/`).

## [0.0.6] - 2026-12-25

### Alterado
- **Janela própria de aplicativo (`internal/appwin`):** o `ctrlqr.exe` agora abre uma janela limpa e independente (`780x620`, sem abas e sem barra de endereço) usando um perfil temporário isolado que é limpo automaticamente ao encerrar — não abre mais abas no navegador do usuário.
- **Layout edge-to-edge no painel do PC (`web/setup.html`):** ajustado para preencher a janela própria de ponta a ponta; ao fechar a janela o app continua ativo na bandeja do Windows, e ao clicar em **Encerrar CtrlQR** (no PC ou no celular) a janela fecha automaticamente.
- Flag `-no-browser` substituída por `-no-window` (para iniciar 100% silencioso direto na bandeja).

## [0.0.5] - 2026-12-25

### Adicionado
- **Botão de Power no controle remoto:**
  - 1 toque curto congela/descongela todos os botões, trackpad e abas (`CONTROLE CONGELADO`) para evitar toques acidentais.
  - Segurar por **10 segundos** (com barra de progresso e contagem regressiva) encerra completamente o `ctrlqr.exe` no computador e desliga o Wi-Fi Direct.
- **Bandeja do Windows (System Tray) silenciosa (`internal/tray`):** compilado com `-H=windowsgui` (sem janela preta de terminal), rodando perto do relógio com menu nativo (*Abrir Painel / QR Code*, *Desconectar / Novo QR* e *Encerrar CtrlQR*).
- **Controles do app embutidos no painel do navegador (`/setup`):** agora é possível desconectar/rotacionar QR e encerrar o `ctrlqr.exe` (`POST /api/shutdown`) direto pela tela local do PC.
- **Abrir Link do celular direto no PC:** botão `Abrir Link` na gaveta de teclado com validação estrita de URLs `http://`/`https://`.
- **Atalhos de Palco / TV na gaveta:** Projetor (`Win+P`), Área de Trabalho (`Win+D`) e Bloquear PC (`LockWorkStation` nativo via `user32.dll`).
- **Modo Arrastar (Drag Lock) no Trackpad:** toque duplo mantendo o dedo na tela segura o botão esquerdo do mouse (`MouseDown`/`MouseUp`) para arrastar janelas ou selecionar texto.

### Alterado
- **Navegação separada na base:** barra inferior dedicada (`Controle` | `Slides`), separando claramente os modos principais das utilidades do topo.
- **Aba `Slides` minimalista:** agora contém apenas os dois botões essenciais (**PRÓXIMO** e **VOLTAR**) em tela cheia.

## [0.0.4] - 2026-12-25

### Alterado
- **Reestilização visual completa (Preto fosco, cinza neutro e branco suave):**
  - Removidos brilhos neon, gradientes azulados e emojis Unicode; substituídos por uma estética industrial monocromática inspirada em hardware físico (`#0a0a0b`, `#121214`, `#18181b`, `#202024`, texto `#d6d6da`).
  - Todos os ícones (Direcional, Play/Pause, Volume, Teclado, Slides) redesenhados em SVG minimalista próprio.
  - Trackpad com acabamento rebaixado e textura sutil de micro-pontos; teclas com relevo fosco discreto e tipografia monoespaçada para indicadores técnicos.
  - Painel local do PC (`/setup`) reestilizado na mesma identidade monocromática limpa com passos numerados (`01` / `02`).

## [0.0.3] - 2026-12-25

### Adicionado
- **Modo Wi-Fi Direct / SoftAP no Windows (`internal/hotspot`):** o `ctrlqr.exe` cria automaticamente uma rede Wi-Fi privada temporária (`CtrlQR-XXXX` + senha WPA2 aleatória) sem precisar de permissão de administrador, sem roteador e sem desconectar o PC da rede atual.
- **Isolamento estrito de interface (`ListenBound`):** o servidor agora escuta apenas no IP da interface virtual do Wi-Fi Direct (ex: `192.168.137.1`) e em `127.0.0.1` para o painel `/setup` — nunca em `0.0.0.0`.
- **Fluxo de 2 QR Codes no painel `/setup` e terminal:** Passo 1 (QR Code de Wi-Fi para conectar com 1 toque) e Passo 2 (QR Code do controle remoto), além da flag `-lan` para usar a rede existente como fallback.

### Alterado
- **Nova tela principal do app remoto:** agora abre direto com um **Direcional (D-Pad)** funcional (com suporte a segurar pressionado + botão central `OK` + atalhos de canto `Esc`, `Play/Pause`, `Vol-`, `Vol+`) e o **Trackpad** completo logo abaixo.
- **Botão dedicado `Slides`** no topo para alternar instantaneamente para o modo **Passador de Slides** (e botão `← Controle` para voltar).
- **Gaveta rápida `⌨`** no topo para acesso imediato ao teclado/ditado por voz e controles extras de mídia.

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
