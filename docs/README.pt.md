[English](../README.md) | [中文](README.zh.md) | [हिन्दी](README.hi.md) | [Español](README.es.md) | [العربية](README.ar.md) | [Français](README.fr.md) | [বাংলা](README.bn.md) | **Português** | [Bahasa Indonesia](README.id.md) | [اردو](README.ur.md) | [Русский](README.ru.md) | [Deutsch](README.de.md) | [日本語](README.ja.md) | [Tiếng Việt](README.vi.md) | [한국어](README.ko.md) | [繁體中文](README.zh-tw.md)

# traffic66 — coletor e analisador de tráfego NetFlow, sFlow e IPFIX

**▶ [Demonstração online (somente leitura, dados de exemplo)](https://githubflyideas.github.io/traffic66/demo/)**

Análise de fluxos sFlow, NetFlow e IPFIX em um único programa: quem usa a
banda, para onde vai o tráfego e se os números batem com os contadores de
interface dos próprios equipamentos, em uma interface web e em uma
interface de terminal.

Os seus dados de tráfego ficam no seu próprio servidor: sem telemetria, nada é enviado para lugar nenhum.

Um só programa, nada mais para instalar: sem servidor de base de dados, sem Docker. Corre numa máquina pequena. As versões x86-64 correm em qualquer CPU x86 de 64 bits, incluindo máquinas virtuais antigas; cada versão é verificada num CPU básico emulado antes de ser publicada.

Interface web e de terminal em 16 línguas.

- **Alertas de tráfego (Enterprise, MSP):** e-mail e webhook (JSON, WeCom, DingTalk, Feishu ou Slack) quando um dos endereços mais movimentados sobe ou cai bruscamente.
- **Relatórios agendados (Enterprise, MSP):** o relatório do dia, da semana ou do mês anterior por e-mail, a uma hora escolhida.
- **Backup para S3:** o traffic66 faz backup de si mesmo no Amazon S3 ou num armazenamento compatível com S3 sem parar; com uma frase-passe definida, cada backup é encriptado antes de sair desta máquina.

## Início rápido

1. Baixe o arquivo do seu sistema: [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. Descompacte e execute o programa:

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows: descompacte `traffic66-windows-amd64.zip` e execute `traffic66.exe` (clique duplo funciona).

macOS: antes, execute `xattr -dr com.apple.quarantine .` na pasta.

Baixe `SHA256SUMS` para a mesma pasta do arquivo e confira: `sha256sum -c SHA256SUMS --ignore-missing`; atualização, volta atrás e proxy reverso no [manual](MANUAL.pt.md#12-install-upgrade-reverse-proxy-monitoring).

Depois:

- Interface web: `https://<IP do servidor>:8066`. Ela escuta em todas as interfaces de rede.
- Login: usuário `admin`, senha `traffic66`. O primeiro login obriga a definir uma senha nova.
- Aponte seus equipamentos para o IP do servidor: sFlow UDP 6343, NetFlow v5/v9 UDP 2055, IPFIX UDP 4739 (todas as interfaces; toda porta aceita todos os protocolos).
- Logo após iniciar é normal não haver dados por um momento: um equipamento aparece em **Configurações** segundos após o primeiro pacote e os gráficos ficam cerca de um minuto atrás. NetFlow v9/IPFIX precisam primeiro do template do equipamento; registros de um equipamento que ainda não enviou a taxa de amostragem ficam retidos até 5 minutos (`-sampling-wait`) e depois são contados como 1:1.
- Requisitos: nada para instalar. Não exponha a interface web diretamente à internet: use-a na rede interna ou atrás de um proxy reverso com HTTPS. O HTTPS também pode ser ligado na própria página (Configurações → Certificado SSL): certificados autoassinados e enviados são gratuitos; os automáticos Let's Encrypt são um recurso de registro e precisam que o domínio aponte para este servidor e que as portas 80 e 443 cheguem a ele. Uma instalação nova começa com HTTPS e um certificado autoassinado; mude para HTTP em texto simples em Definições → Certificado SSL, ou inicie com `-http` para forçar texto simples nessa execução. Uma instalação existente mantém o modo atual ao atualizar. O navegador vai avisar sobre o certificado autoassinado; continue mesmo assim.

## Aponte os seus equipamentos para aqui

Troque 192.168.1.10 pelo endereço da máquina que corre o traffic66. Amostragem 1:1000 é um bom começo em ligações gigabit; numa ligação pequena ou numa firewall, envie sem amostragem se o equipamento deixar. São exemplos da documentação de cada fabricante; confira com a sua versão de firmware.

**VyOS** (sFlow, UDP 6343)

```
set system sflow interface eth0
set system sflow sampling-rate 1000
set system sflow polling 30
set system sflow server 192.168.1.10 port 6343
commit
```

**MikroTik RouterOS** (NetFlow v9, UDP 2055)

```
/ip traffic-flow set enabled=yes interfaces=all active-flow-timeout=1m inactive-flow-timeout=15s
/ip traffic-flow target add dst-address=192.168.1.10 port=2055 version=9 v9-template-timeout=1m
```

**Cisco IOS / IOS XE** (NetFlow v9, UDP 2055)

```
flow record TRAFFIC66
 match ipv4 source address
 match ipv4 destination address
 match transport source-port
 match transport destination-port
 match ip protocol
 match interface input
 collect counter bytes long
 collect counter packets long
 collect timestamp sys-uptime first
 collect timestamp sys-uptime last
flow exporter TRAFFIC66
 destination 192.168.1.10
 transport udp 2055
 template data timeout 60
flow monitor TRAFFIC66
 record TRAFFIC66
 exporter TRAFFIC66
 cache timeout active 60
 cache timeout inactive 15
interface GigabitEthernet0/1
 ip flow monitor TRAFFIC66 input
```

**FortiGate** (NetFlow v9, UDP 2055; FortiOS 7.2 and later)

```
config system netflow
    set active-flow-timeout 60
    set inactive-flow-timeout 15
    set template-tx-timeout 60
    config collectors
        edit 1
            set collector-ip 192.168.1.10
            set collector-port 2055
        next
    end
end
config system interface
    edit "wan1"
        set netflow-sampler both
    next
end
```

**pfSense**: instale o pacote softflowd e em **Services > softflowd** escolha a interface, host 192.168.1.10, porta 2055, versão 9. No pfSense Plus também há **Firewall > Packet Flow Data (pflow)**.

**OPNsense**: em **Reporting > NetFlow** escolha as interfaces, versão 9, destino 192.168.1.10:2055 e carregue em Apply.

## Comandos comuns

O uso normal não precisa de parâmetros: basta executar `./traffic66`. As opções abaixo são só para casos especiais.

- `./traffic66`  
  Iniciar com os padrões acima.

- `./traffic66 -addr :9000`  
  Interface web na porta 9000 em vez de 8066.

- `./traffic66 -listen sflow=:6343,netflow=:9995,ipfix=:4739`  
  Mudar as portas dos coletores (aqui NetFlow na 9995).

- `./traffic66 -addr 192.168.1.10:8066 -listen sflow=192.168.1.10:6343,netflow=192.168.1.10:2055,ipfix=192.168.1.10:4739`  
  Escutar só em um endereço IP em vez de todas as interfaces.

- `./traffic66 -data /var/lib/traffic66`  
  Guardar os dados em outro diretório (padrão: `traffic66-data` ao lado do programa).
- `./traffic66 -min-free auto`  
  Manter espaço livre no disco de dados; o detalhe de fluxos mais antigo sai primeiro e os resumos ficam (`0` desliga).

- `./traffic66 passwd`  
  Definir ou redefinir a senha do admin (com `-data DIR` se usar um).

- `traffic66.exe interfaces`  
  Windows: listar as placas de rede (nome e número).

- `traffic66.exe -capture Wi-Fi`  
  Windows: analisar o tráfego deste PC nessa placa (nome ou número). Requer Npcap (npcap.com).

- `./traffic66 interfaces`  
  Linux, macOS: listar as placas de rede.

- `sudo ./traffic66 -capture eth0`  
  Linux: analisar o tráfego desta máquina na eth0 (macOS: `-capture en0`).

- `./traffic66 tui`  
  Interface de terminal na máquina do traffic66.

- `TRAFFIC66_PASSWORD='your-password' ./traffic66 tui -server http://192.168.1.10:8066 -user admin`  
  Interface de terminal conectada a um traffic66 remoto.

- `./traffic66 demo`  
  Experimentar com equipamentos simulados. A primeira execução gera antes um dia de histórico simulado e o mesmo dia da semana passada (alguns segundos, mais em discos lentos) e depois abre a interface web.

- `./traffic66 backup`  
  Cópia de segurança do diretório de dados (pare o traffic66 antes; cópia verificada).

- `./traffic66 -s3-bucket BUCKET -s3-every 24h`  
  Backup para S3 em funcionamento (ver o manual; `TRAFFIC66_S3_PASSPHRASE` encripta).

- `./traffic66 restore ARQUIVO`  
  Restaurar uma cópia (`-check ARQUIVO` só verifica). Adicione `-data DIRETÓRIO` só se usar um diretório de dados personalizado.

## Capturas de tela

<img src="images/overview.png" alt="Visão geral" width="49%"> <img src="images/topn.png" alt="TOP" width="49%">

<img src="images/billing.png" alt="Faturamento" width="100%">

<img src="images/geo.png" alt="Geografia e redes" width="49%"> <img src="images/interfaces.png" alt="Conferência de interfaces" width="49%">

<img src="images/tui-top.png" alt="TUI" width="49%">

<img src="images/paths.png" alt="Caminhos de fluxo" width="49%"> <img src="images/findings.png" alt="Achados" width="49%">

## Manual completo

Na interface web: **Ajuda** no menu. No GitHub: [MANUAL.pt.md](MANUAL.pt.md)

16 idiomas. Gratuito para uso não comercial; uma empresa pode avaliar por menos de 32 dias e depois precisa de uma licença comercial ([licença](../LICENSING.md)).

- **Grátis**: uso não comercial (pessoal, escolas, organizações beneficentes, pesquisa, governo) e avaliação por uma empresa durante menos de 32 dias. Qualquer outro uso exige uma licença comercial. Detalhes: [LICENSING.md](../LICENSING.md).

| | Grátis | Standard | Enterprise | MSP |
|---|---|---|---|---|
| Coleta de fluxos, Visão geral, TOP, detalhes do tráfego, registros de fluxo, caminhos de fluxo, Geo e redes, inteligência de ameaças, pcap offline | ✓ | ✓ | ✓ | ✓ |
| Backup para S3 em funcionamento (encriptação opcional antes de sair desta máquina) | ✓ | ✓ | ✓ | ✓ |
| Contas | 3 | 10 | ilimitadas | ilimitadas |
| Relatórios e páginas | marca “traffic66 NÃO REGISTRADO” | sem marca | sem marca | sem marca |
| Uso em produção por uma empresa | – (apenas avaliação, menos de 32 dias) | ✓ | ✓ | ✓ |
| Detecções, Faturamento (por linha de produto, pool de cobrança, grupo de IP ou IP único; preços por percentil 95 e volume com valores; exportação, extratos mensais), Verificação de interfaces, Inventário | – | – | ✓ | ✓ |
| Faturamento de clientes (clientes, contratos, faturas congeladas) e custo upstream (fornecedores, links, contratos de custo, margem, extratos de fornecedores) | – | – | ✓ | ✓ |
| Contas somente leitura, gráficos incorporados, o seu próprio logotipo | – | – | ✓ | ✓ |
| Entrada com LDAP / Active Directory, syslog para um SIEM | – | – | ✓ | ✓ |
| Alertas de tráfego por e-mail e webhook, relatório agendado por e-mail | – | – | ✓ | ✓ |
| Marca branca (o seu próprio nome de produto) | – | – | – | ✓ |
| Preço | grátis | consulte-nos | consulte-nos | consulte-nos |

Licença por assinatura ou perpétua. Para comprar, envie o número de instalação exibido no rodapé de cada página para route66traffic66@gmail.com.
