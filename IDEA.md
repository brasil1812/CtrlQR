# CtrlQR — Controle Remoto Local via QR Code (Zero-Install)

## Conceito Principal
Um aplicativo portátil (sem instalação) para computador que gera um QR Code e transforma qualquer celular em um controle remoto (touchpad, teclado, mídia, apresentações) **sem instalar nada no celular** e **sem precisar de internet**.

## Arquitetura Base
- **No celular (Zero-Install):** O QR Code abre um endereço local direto no navegador do celular (Chrome/Safari). Pode funcionar como PWA em tela cheia.
- **No computador (Zero-Install Portátil):** Um único executável portátil (ex: `.exe` em Go ou Rust com o HTML/JS do controle embutido no binário). Basta dar dois cliques para rodar; ao fechar, não deixa rastros no sistema.
- *(Alternativa extrema sem software no PC: dongle USB com ESP32-S3 / Raspberry Pi Zero atuando como teclado/mouse HID + Wi-Fi próprio).*

## Estabilidade e Performance Local (Sem Internet)
1. **Protocolo:** WebSocket local (latência de 2–5 ms em LAN/Wi-Fi).
2. **Controle de fluxo do mouse:** Enviar deltas relativos (`dx, dy`) agrupados via `requestAnimationFrame` (~60Hz) em formato compacto para evitar fila de pacotes e atraso no cursor.
3. **Resiliência no celular:**
   - `Wake Lock API` para impedir a tela do celular de apagar durante o uso.
   - `Heartbeat` (ping/pong) + reconexão automática transparente caso o sinal oscile ou o usuário troque de aba.
4. **Segurança local:** Token aleatório de sessão gerado a cada execução e embutido na URL do QR Code (impede acesso não autorizado na mesma rede).

## Conexão Sem Estar na Mesma Rede Wi-Fi
### Opção Principal: O próprio PC cria a rede Wi-Fi (Wi-Fi Direct / SoftAP)
- No Windows 10/11, o app portátil usa a API nativa **Wi-Fi Direct (`WiFiDirectAdvertisementPublisher` com `LegacySettings`)** para criar uma rede Wi-Fi temporária direta (SSID e senha aleatórios) **sem precisar de permissão de administrador** e sem desconectar o PC da rede atual.
- **Fluxo com 2 QR Codes (ou Captive Portal):**
  1. App gera um **QR Code de Wi-Fi** (`WIFI:T:WPA;S:<SSID>;P:<SENHA>;;`) → o celular lê com a câmera e conecta direto no PC com 1 toque.
  2. Assim que o celular conecta, o app pode:
     - Abrir a tela do controle automaticamente usando um **mini Captive Portal** (DNS/HTTP local), **ou**
     - Trocar o QR Code na tela do PC para o link do controle (`http://192.168.x.x:8080/?token=...`).

### Planos B (Fallback)
- **Mesma rede Wi-Fi (roteador local):** Detecção automática do IP local caso ambos já estejam na mesma rede.
- **Hotspot do celular (com dados móveis desligados):** Caso o PC não tenha suporte a criar SoftAP.

## Segurança e Proteção Contra Ataques Locais (DoS / Invasão)
1. **Zero exposição à internet:** O servidor é 100% local (sem IP público ou port-forwarding).
2. **Isolamento de interface (Bind específico):** No Modo Wi-Fi Direct, o servidor escuta **apenas** no IP da interface virtual criada (ex: `192.168.137.1`), nunca em `0.0.0.0`. Mesmo que o PC esteja em um Wi-Fi público ao mesmo tempo, ninguém da rede pública enxerga o servidor.
3. **Rede WPA2/WPA3 efêmera:** No Modo Wi-Fi Direct, SSID e senha forte aleatória são gerados por sessão — quem não tem a senha não consegue nem mandar pacotes ao servidor.
4. **Trava de cliente único (Single-Session Lock):** Após o primeiro celular autenticar com o token do QR Code, o pareamento trava automaticamente; qualquer outro IP é recusado imediatamente.
5. **Proteção contra Flood / DoS / Slowloris:**
   - Limite rígido de conexões simultâneas (ex: máx. 3–5 sockets no total).
   - Rate limit por IP com bloqueio temporário (ban list em memória) em caso de abuso.
   - Limite minúsculo de payload (ex: máx. 1 KB por mensagem WebSocket e 4 KB de headers).
   - Timeouts agressivos (`ReadHeaderTimeout` ~2s) para impedir conexões lentas travando o servidor.
6. **Porta aleatória + Token forte:** Porta alta aleatória a cada execução (embutida no QR Code), token criptográfico de 128+ bits validado antes do upgrade do WebSocket e verificação de `Origin`.
7. **Prioridade física (Kill Switch):** Atalho de emergência no PC (ex: `Ctrl+Alt+Esc`) para derrubar a sessão instantaneamente.

## Modos de Controle Planejados
- **Touchpad:** 1 dedo (mover/clicar), 2 dedos (scroll / clique direito), pinça (zoom).
- **Apresentação (Passador de Slides):**
  - **Layout ergonômico (sem olhar para a tela):** Botão gigante de *Próximo* (~65% da tela) + *Anterior* separado, além de gestos de deslizar e tema 100% preto (ideal para auditório escuro e telas AMOLED).
  - **Confirmação tátil real (Vibração):** O celular só vibra (`navigator.vibrate`) quando o PC confirma via WebSocket que o comando foi executado (1 vibração curta = avançou; 2 curtas = voltou).
  - **Atalhos de palco:** Iniciar/sair da apresentação (`F5` / `Esc`), escurecer/clarear tela do projetor (`B` / `W` — funciona no PowerPoint e Google Slides).
  - **Cronômetro com alertas silenciosos:** Timer configurável (ex: 15 min) que vibra discretamente na mão quando faltar 5 min, 1 min e ao encerrar o tempo.
  - **Ponteiro Laser / Destaque:** Segurar um botão e mexer o celular (giroscópio) ou arrastar o dedo para mover o laser na tela (usando `Ctrl+L` no PowerPoint ou overlay no PC).
  - **Notas rápidas (Cola do apresentador):** Área opcional no celular para colar tópicos/lembretes por slide.
- **Mídia / Sofá:** Play/Pause, Volume, Mudo, Avançar/Voltar 10s, Tela cheia, Alt+Tab.
- **Teclado:** Entrada de texto usando o teclado nativo (e ditado por voz) do celular.
