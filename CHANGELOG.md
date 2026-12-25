# Changelog

Todas as mudanças relevantes do **CtrlQR** serão registradas neste arquivo.

O formato segue o padrão [Keep a Changelog](https://keepachangelog.com/pt-BR/1.1.0/) e o versionamento segue [Semantic Versioning](https://semver.org/lang/pt-BR/).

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
