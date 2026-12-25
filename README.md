# CtrlQR

> Controle remoto local para computador via QR Code — **zero instalação no celular**, **portátil no PC** e **100% offline**.

## O que é o CtrlQR?

O **CtrlQR** é um aplicativo portátil que você executa no computador sem precisar instalar nada. Ao abrir, ele gera um QR Code que transforma qualquer celular em um controle remoto completo direto pelo navegador — sem depender de internet e sem precisar estar na mesma rede Wi-Fi.

## Principais Recursos Planejados

- **Zero instalação no celular:** Funciona direto no navegador (Chrome/Safari) como Web App (PWA).
- **Portátil no PC:** Executável único sem instalador e sem deixar rastros no sistema.
- **Conexão direta sem roteador:** Cria uma rede Wi-Fi temporária no próprio PC via **Wi-Fi Direct / SoftAP** (com fallback para rede local existente).
- **Ultra baixa latência:** Comunicação local via WebSocket com envio otimizado de deltas (`dx, dy`) a 60Hz.
- **Segurança local reforçada:** Bind exclusivo na interface virtual, senha WPA2/WPA3 aleatória por sessão, trava de cliente único, porta aleatória, token criptográfico de 128+ bits, rate limit e kill switch físico.
- **Modos de controle:**
  - **Touchpad:** cursor, cliques, scroll com 2 dedos e zoom.
  - **Passador de Slides:** botão gigante sem precisar olhar, confirmação real por vibração, tela preta/branca (`B`/`W`), cronômetro silencioso, ponteiro laser virtual e notas rápidas.
  - **Mídia / Sofá:** play/pause, volume, mudo, avançar/voltar e tela cheia.
  - **Teclado:** digitação e ditado por voz direto pelo teclado nativo do celular.

## Como compilar e executar (Windows)

```powershell
# Compilar o executável portátil único (sem CGO)
go build -ldflags="-s -w" -o ctrlqr.exe ./cmd/ctrlqr

# Executar (gera QR Code no terminal e abre o painel local no navegador)
.\ctrlqr.exe
```

Opções disponíveis:
- `-port 8080` — define uma porta fixa (padrão: `0`, porta aleatória a cada execução).
- `-no-browser` — não abre a janela local do QR Code no navegador.

## Documentação

- [IDEA.md](IDEA.md) — Especificação inicial de arquitetura, conectividade e segurança.
- [CHANGELOG.md](CHANGELOG.md) — Histórico completo de versões a partir da `0.0.1`.

## Status

🚀 **v0.0.2** — Protótipo funcional em Go (`ctrlqr.exe`) com QR Code, Passador de Slides, Touchpad, Mídia/Teclado e segurança local. Próximo passo (`v0.0.3`): criação automática de rede Wi-Fi Direct / SoftAP no Windows.
