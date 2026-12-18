[English](MANUAL.md) | [中文](MANUAL.zh.md) | [हिन्दी](MANUAL.hi.md) | [Español](MANUAL.es.md) | [العربية](MANUAL.ar.md) | [Français](MANUAL.fr.md) | [বাংলা](MANUAL.bn.md) | **Português** | [Bahasa Indonesia](MANUAL.id.md) | [اردو](MANUAL.ur.md) | [Русский](MANUAL.ru.md) | [Deutsch](MANUAL.de.md) | [日本語](MANUAL.ja.md) | [Tiếng Việt](MANUAL.vi.md) | [한국어](MANUAL.ko.md) | [繁體中文](MANUAL.zh-tw.md)

# traffic66 — coletor e analisador de tráfego NetFlow, sFlow e IPFIX

Análise de fluxos sFlow, NetFlow e IPFIX em um único programa: quem usa a
banda, para onde vai o tráfego e se os números batem com os contadores de
interface dos próprios equipamentos, em uma interface web e em uma
interface de terminal.

Uma alternativa auto-hospedada ao ntopng, ElastiFlow, pmacct com Grafana ou
aos módulos de fluxo do PRTG e do SolarWinds NTA, para monitoramento de rede
(network monitoring), monitoramento de banda (bandwidth monitoring), maiores
consumidores (top talkers), detecção de DDoS e varreduras e análise de pcap,
sem Elasticsearch, Kafka nem um banco de dados separado.

- Um único executável para Windows, Linux e macOS; sem banco de dados para instalar, funciona offline.
- Os seus dados de tráfego ficam no seu próprio servidor: sem telemetria, nada é enviado para nós nem para nenhuma nuvem. O traffic66 só se conecta aonde você configurar (o seu resolvedor DNS, SNMP para os seus equipamentos, o seu servidor syslog ou LDAP) ou quando você clica para atualizar o banco de dados geográfico.
- sFlow v5, NetFlow v5/v9 e IPFIX em qualquer porta UDP, ou captura local a partir de uma interface.
- Confere os próprios números com os contadores de interface (sFlow ou SNMP) e explica por que diferem.
- Encontra varreduras, tentativas de senhas, movimento lateral, envios incomuns, inundações e tráfego de listas de ameaças, inclusive através da amostragem.
- `traffic66 capture.pcap` analisa capturas de pacotes sem configurar nada.
- 16 idiomas. Gratuito para uso não comercial; uma empresa pode avaliar por menos de 32 dias e depois precisa de uma licença comercial ([licença](#licence)).

![Visão geral: detecções abertas, banda por aplicação em comparação com o mesmo horário de ontem, principais clientes e serviços](images/overview.png)

<sub>Todas as capturas de tela vêm do `traffic66 demo`, uma rede corporativa simulada.</sub>

<a id="contents"></a>

## Conteúdo

1. [Início rápido](#1-quick-start)
2. [Exemplos](#2-examples)
3. [Usuários e senhas](#3-users-and-passwords)
4. [Enviar fluxos dos seus equipamentos](#4-send-flows-from-your-devices)
5. [Verificar se os fluxos estão chegando](#5-check-that-flows-arrive)
6. [Interfaces e contadores](#6-interfaces-and-counters)
7. [Nomes, países e listas de ameaças](#7-names-countries-and-threat-lists)
8. [Usando a interface web](#8-using-the-web-ui)
9. [Pcap offline, interface de terminal, captura local](#9-offline-pcap-terminal-ui-local-capture)
10. [Opções e dados](#10-options-and-data)
11. [Segurança e solução de problemas](#11-security-troubleshooting)
12. [Instalação, atualização, proxy reverso, monitoramento](#12-install-upgrade-reverse-proxy-monitoring)

<a id="1-quick-start"></a>

<a id="1-try-the-demo"></a>

## 1. Início rápido

1. Baixe o arquivo do seu sistema: [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. Descompacte e execute o programa:

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows: descompacte `traffic66-windows-amd64.zip` e execute `traffic66.exe` (clique duplo funciona).

macOS: antes, execute `xattr -dr com.apple.quarantine .` na pasta.

Depois:

- Interface web: `http://<IP do servidor>:8066`. Ela escuta em todas as interfaces de rede.
- Login: usuário `admin`, senha `traffic66`. O primeiro login obriga a definir uma senha nova.
- Aponte seus equipamentos para o IP do servidor: sFlow UDP 6343, NetFlow v5/v9 UDP 2055, IPFIX UDP 4739 (todas as interfaces; toda porta aceita todos os protocolos).

<a id="2-examples"></a>

<a id="2-install"></a>

## 2. Exemplos

<a id="command-cheat-sheet"></a>

### Resumo de comandos

| Tarefa | Comando |
|---|---|
| Coletar sFlow 6343, NetFlow v5/v9 2055, IPFIX 4739 (padrão) | `./traffic66` |
| Só sFlow, UDP 6343 | `./traffic66 -listen sflow=:6343` |
| Só NetFlow v5/v9 na 2055 e IPFIX na 4739 | `./traffic66 -listen netflow=:2055,ipfix=:4739` |
| Outras portas UDP | `./traffic66 -listen netflow=:9995,sflow=:6344` |
| Coletores em um só IP | `./traffic66 -listen sflow=10.0.0.5:6343,netflow=10.0.0.5:2055,ipfix=10.0.0.5:4739` |
| Interface web em IP e porta definidos | `./traffic66 -addr 10.0.0.5:8080` |
| Interface web só nesta máquina | `./traffic66 -addr 127.0.0.1:8066` |
| Interface web por HTTPS | `./traffic66 -tls` |
| Diretório de dados | `./traffic66 -data /var/lib/traffic66` |
| Manter 7 dias de detalhe | `./traffic66 -retention-days 7` |
| Memória: 20% da RAM para o banco | `./traffic66 -memory 0.20` |
| Listar placas de rede para captura local | `./traffic66 interfaces` |
| Capturar a placa de rede local (Linux) | `sudo ./traffic66 -capture eth0 -listen ""` |
| Capturar a placa de rede local (macOS) | `sudo ./traffic66 -capture en0 -listen ""` |
| Capturar a placa de rede local (Windows, requer Npcap) | `.\traffic66.exe -capture Wi-Fi -listen ""` |
| Definir ou redefinir a senha do admin (com -data DIR se usar) | `./traffic66 passwd` |
| Senha aleatória para admin, exibida | `./traffic66 passwd -generate` |
| Adicionar usuário ou trocar a senha dele | `./traffic66 passwd -user alice` |
| Listar usuários | `./traffic66 passwd -list` |
| Senha só para esta execução (scripts, contêineres) | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66` |
| Interface de terminal na máquina do traffic66 | `./traffic66 tui` |
| Interface de terminal para um servidor remoto | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66 tui -server http://192.0.2.50:8066 -user admin` |
| Idioma da interface de terminal | `./traffic66 tui -lang ja` |
| Analisar arquivo de captura | `./traffic66 capture.pcap` |
| Enviar fluxos de teste a um coletor | `./traffic66 simulate -to 192.0.2.50` |
| Demo com equipamentos simulados | `./traffic66 demo` |
| Todas as opções | `./traffic66 serve -h` |

Idioma da interface web: no rodapé do menu (sem opção). O resto: `traffic66 serve -h`.

<a id="device-configuration"></a>

### Configuração dos equipamentos

`192.0.2.50` é o traffic66, `192.0.2.1` o equipamento; timeouts e taxas de amostragem: [seção 4](#4-send-flows-from-your-devices).

```
! Cisco IOS-XE, NetFlow v9 (IPFIX: add "export-protocol ipfix" and use "transport udp 4739")
flow exporter T66
 destination 192.0.2.50
 transport udp 2055
 option sampler-table
flow monitor T66
 exporter T66
 record netflow ipv4 original-input
 cache timeout active 60
interface GigabitEthernet0/0/0
 ip flow monitor T66 input
```

```
# Huawei CloudEngine, sFlow
sflow agent ip 192.0.2.1
sflow collector 1 ip 192.0.2.50
interface 10GE1/0/1
 sflow sampling collector 1
 sflow sampling rate 4096
 sflow sampling inbound
 sflow counter collector 1
 sflow counter interval 30
```

```
# Huawei AR/NE, NetStream (NetFlow v9)
ip netstream export version 9
ip netstream export host 192.0.2.50 2055
ip netstream timeout active 1
interface GigabitEthernet0/0/1
 ip netstream inbound
 ip netstream sampler fix-packets 1000 inbound
```

```
# H3C Comware 7, sFlow
sflow agent ip 192.0.2.1
sflow collector 1 ip 192.0.2.50
interface Ten-GigabitEthernet1/0/1
 sflow sampling-rate 4096
 sflow flow collector 1
 sflow counter interval 30
 sflow counter collector 1
```

```
# Juniper EX/QFX, sFlow
set protocols sflow collector 192.0.2.50 udp-port 6343
set protocols sflow sample-rate ingress 4096
set protocols sflow interfaces ge-0/0/0

# Arista EOS, sFlow
sflow sample 4096
sflow destination 192.0.2.50
sflow run
```

```
# MikroTik RouterOS 7, NetFlow v9 (IPFIX: version=ipfix port=4739)
/ip traffic-flow set enabled=yes interfaces=all active-flow-timeout=1m
/ip traffic-flow target add dst-address=192.0.2.50 port=2055 version=9

# Linux host, softflowd
softflowd -i eth0 -n 192.0.2.50:2055 -v 9 -t maxlife=60
```

### Abrir o firewall

```
sudo firewall-cmd --permanent --add-port={6343,2055,4739}/udp --add-port=8066/tcp && sudo firewall-cmd --reload   # RHEL, Fedora
sudo ufw allow proto udp to any port 6343,2055,4739 && sudo ufw allow 8066/tcp                          # Ubuntu, Debian
New-NetFirewallRule -DisplayName traffic66 -Direction Inbound -Protocol UDP -LocalPort 6343,2055,4739 -Action Allow   # Windows
New-NetFirewallRule -DisplayName traffic66-web -Direction Inbound -Protocol TCP -LocalPort 8066 -Action Allow
```

Permita as portas do coletor apenas a partir dos dispositivos que exportam para este servidor.

O coletor mantém uma quantidade limitada de estado. Somando todos os exportadores NetFlow e IPFIX, ele guarda no máximo 100.000 templates, 1.048.576 campos de template e 32 MB de conjuntos de dados à espera do seu template, e no máximo 250.000 registros à espera de uma taxa de amostragem; uma sessão de exportador guarda no máximo 512 templates, e um endereço de origem pode abrir no máximo 256 domínios de observação. A tabela comporta 10.000 exportadores (agentes sFlow: 10.000, no máximo 1.024 a partir de um mesmo endereço de origem). Quando está cheia, um exportador que não entregou nenhum registro cede o lugar a um novo, e o mesmo vale para um que ficou em silêncio por mais de 10 minutos. Os exportadores que entregam registros mantêm o seu lugar.

### Interface web só nesta máquina, via SSH

```
./traffic66 -addr 127.0.0.1:8066                 # on the server
ssh -L 8066:127.0.0.1:8066 user@192.0.2.50        # on your PC, then open http://127.0.0.1:8066
```

### Como serviço: Linux (systemd)

```
sudo mkdir -p /opt/traffic66 && curl -fsSL https://github.com/githubflyideas/traffic66/releases/latest/download/traffic66-linux-amd64.tar.gz | sudo tar xz -C /opt/traffic66 --strip-components=1
sudo useradd --system --no-create-home --shell /usr/sbin/nologin traffic66
sudo install -d -o traffic66 -g traffic66 /var/lib/traffic66
sudo -u traffic66 /opt/traffic66/traffic66 passwd -data /var/lib/traffic66
```

`/etc/systemd/system/traffic66.service`:

```
[Unit]
Description=traffic66 flow analytics
After=network-online.target

[Service]
User=traffic66
ExecStart=/opt/traffic66/traffic66 -data /var/lib/traffic66
Restart=on-failure
MemoryMax=2G
#AmbientCapabilities=CAP_NET_RAW CAP_NET_ADMIN   # only for local capture

[Install]
WantedBy=multi-user.target
```

Recomendado: aumente o buffer de recepção UDP do kernel (primeira linha) para que o kernel não descarte datagramas de fluxo sob carga:

```
echo 'net.core.rmem_max=16777216' | sudo tee /etc/sysctl.d/90-traffic66.conf && sudo sysctl --system
sudo systemctl daemon-reload && sudo systemctl enable --now traffic66
journalctl -u traffic66 -f
```

### Como serviço: Windows

```
$a = New-ScheduledTaskAction -Execute 'C:\traffic66\traffic66.exe' -Argument '-data C:\traffic66\traffic66-data'
$s = New-ScheduledTaskSettingsSet -ExecutionTimeLimit ([TimeSpan]::Zero) -RestartCount 999 -RestartInterval (New-TimeSpan -Minutes 1)
Register-ScheduledTask -TaskName traffic66 -Action $a -Trigger (New-ScheduledTaskTrigger -AtStartup) -Settings $s -User 'NT AUTHORITY\SYSTEM' -RunLevel Highest
Start-ScheduledTask -TaskName traffic66
```

### Como serviço: macOS

Descompacte em `/usr/local/traffic66`, remova o atributo de quarentena, execute `traffic66 passwd -data "/Library/Application Support/traffic66"` e inicie por um LaunchDaemon cujos `ProgramArguments` sejam o programa, `-data` e esse diretório, com `RunAtLoad` e `KeepAlive`.

<a id="3-users-and-passwords"></a>

## 3. Usuários e senhas

Uma instalação nova entra como `admin` / `traffic66`, e o primeiro login
pede uma nova senha antes de mostrar qualquer outra coisa (a demo mantém
`traffic66`). Depois, **Conta**, no pé do menu, troca a sua senha; o
administrador (`admin`) também adiciona e remove usuários e redefine as
senhas deles ali. Também é possível entrar com LDAP / Active Directory
([abaixo](#entrar-com-ldap--active-directory)).

Os usuários ficam guardados como hashes com salt em `password`, no diretório
de dados. O mesmo pode ser feito na máquina do traffic66 com um único
comando (adicione `-data …` quando o traffic66 roda com ele):

| Para | Comando |
|---|---|
| Trocar a senha de `admin` | `traffic66 passwd` |
| Adicionar `alice` ou trocar a senha dela | `traffic66 passwd -user alice` |
| Remover `alice` | `traffic66 passwd -user alice -delete` |
| Listar os usuários | `traffic66 passwd -list` |

As mudanças valem na hora. Fora a gestão de usuários, todos os usuários têm
os mesmos direitos. Para scripts e contêineres, `TRAFFIC66_PASSWORD=…` (ou `-password`) aceita só
`-user` com essa senha naquela execução. Cinco senhas erradas em um minuto
bloqueiam o endereço por um minuto.

A opção `-password` faz o mesmo para uma execução, mas está obsoleta: uma senha na linha de comando aparece na lista de processos, por isso use `TRAFFIC66_PASSWORD` ou o arquivo de senhas. O mesmo vale para `traffic66 tui -password`.

<a id="4-send-flows-from-your-devices"></a>

### Entrar com LDAP / Active Directory

Instalações com licença Enterprise ou MSP podem deixar cada pessoa entrar com a conta do diretório. Configure como `admin` em **Configurações → Autenticação externa**, ou na linha de comando:

```
# Active Directory
TRAFFIC66_LDAP_PASSWORD='…' traffic66 serve \
  -ldap ldaps://dc1.corp.example \
  -ldap-bind-dn "CN=svc-traffic66,OU=Service,DC=corp,DC=example" \
  -ldap-base "DC=corp,DC=example" \
  -ldap-group "CN=NetOps,OU=Groups,DC=corp,DC=example" \
  -ldap-admin-group "CN=NetOps-Admins,OU=Groups,DC=corp,DC=example"

# OpenLDAP: -ldap-preset openldap
```

As configurações salvas na página ficam em `ldap.json` no diretório de dados (legível só pelo usuário do traffic66, pois contém a senha da conta de serviço) e passam a valer sobre as opções. **Testar** faz uma entrada passo a passo e mostra onde ela para. Todas as opções estão no [manual em inglês](MANUAL.md#signing-in-with-ldap--active-directory).

- Um nome que também é uma conta local sempre é a conta local. `admin` continua local e entra mesmo com o diretório fora do ar.
- Quem é desativado ou sai do grupo no diretório perde a sessão em cinco minutos. Se o diretório não responder, as sessões continuam.
- Administradores do diretório mudam a instalação, mas não as contas locais nem as configurações do diretório.
- Se a licença terminar, a entrada pelo diretório para; as contas locais e todo o resto continuam. Tokens de API e Basic auth são só para contas locais.

## 4. Enviar fluxos dos seus equipamentos

`192.0.2.50` é o traffic66, `192.0.2.1` o equipamento. Configure o timeout
ativo em 60 segundos, faça os equipamentos NetFlow/IPFIX exportarem as
opções do sampler e amostre **todas as interfaces na entrada** (ou só as de
borda): assim cada pacote conta uma vez. Taxas sFlow: cerca de 1:1000 para
1 Gb/s, 1:4096 para 10 Gb/s, 1:8192 para 40/100 Gb/s.

Configuração para Cisco, Huawei, H3C, Juniper, Arista, MikroTik e softflowd: [Exemplos → Configuração dos equipamentos](#device-configuration).

<a id="5-check-that-flows-arrive"></a>

## 5. Verificar se os fluxos estão chegando

**Configurações** lista em segundos cada equipamento que envia algo:
protocolo, taxa de amostragem, perdas, as interfaces que ele amostra e o que
corrigir quando o status não está verde. As perdas sFlow são separadas em
perdas no caminho (aumente `net.core.rmem_max` se `netstat -su` mostrar
erros de buffer) e amostras que o próprio equipamento descartou.

Logo após iniciar, uma pequena espera é normal: os gráficos ficam cerca de um minuto atrás, os dados NetFlow v9/IPFIX esperam o template do equipamento e os registros de um equipamento que ainda não enviou a taxa de amostragem ficam retidos até 5 minutos (`-sampling-wait`), depois são contados como 1:1 e sinalizados aqui.

![Configurações: cada equipamento com protocolo, amostragem, perdas e o que corrigir](images/sources.png)

Falta um equipamento? Execute `sudo tcpdump -ni any udp port 6343 or udp port 2055
or udp port 4739`: se nada aparecer, é o roteamento, um firewall ou a
configuração do equipamento; se chegam pacotes mas nada aparece em
**Configurações**, é o firewall local ou `-listen`. `traffic66 simulate -to 192.0.2.50`
em outra máquina testa o caminho com equipamentos simulados.

<a id="6-interfaces-and-counters"></a>

## 6. Interfaces e contadores

Os números de fluxo são estimativas (amostras × taxa de amostragem).
**Conferência de interfaces** os compara com os contadores de interface do
equipamento (contadores sFlow, ou SNMP por uma linha `snmp` em Nomes) e diz
por que diferem: interfaces não amostradas, o mesmo tráfego amostrado duas
vezes, perdas no caminho ou uma taxa de amostragem desconhecida. Cada
interface tem um gráfico em bits/s e outro em pacotes/s, entrada em verde e
saída em azul, contadores tracejados.

Em cada linha, **✎** define um nome e um rótulo curto (como *uplink*) e
**☆** a torna a interface padrão (★), na qual as páginas abrem.

Um equipamento que amostra só algumas interfaces mostra também as outras
pontas desses fluxos. Essas **interfaces do outro lado** aparecem por último,
em letra cinza menor: contêm só o tráfego que passou pela interface
amostrada. A interface amostrada é conhecida pela fonte de dados do sFlow ou
pelo campo flowDirection (IPFIX 61); sem ele, é uma interface presente em
90% do tráfego de um equipamento.

![Conferência de interfaces: tráfego de cada interface, e a estimativa de fluxo ao lado do contador do equipamento](images/interfaces.png)

O traffic66 já usa a taxa que o equipamento aplicou, espera por taxas
desconhecidas, compensa perdas de exportação, distribui fluxos longos pelos
seus minutos e soma 18 bytes de overhead Ethernet por pacote ao NetFlow/IPFIX
(`-l2-overhead`).

<a id="7-names-countries-and-threat-lists"></a>

## 7. Nomes, países e listas de ameaças

Clique em qualquer endereço e escolha **Dar um nome…**, ou use
**Inventário**. Os nomes ficam em `inventory.txt` no diretório
de dados:

```
net    10.10.0.0/16    Office LAN                  # your networks
net    203.0.113.0/24  Public servers country=JP    # country: lines on the world map
device 192.0.2.1       Core router
device 192.0.2.9       Branch firewall unsampled    # exports every packet
iface  192.0.2.1 3     ISP uplink speed=1000000000 tag=uplink default
host   10.10.3.27      Finance PC
snmp   192.0.2.1       public                       # read counters over SNMPv2c
snmp   192.0.2.9       s3cret  10.99.0.9:161        # other management address
product Shop vip=203.0.113.10,203.0.113.11  # faturados juntos (Enterprise, MSP)
```

As faixas privadas são sempre suas. As alterações valem ao clicar em
**Salvar**, sem reiniciar.

Países e redes (AS) funcionam desde o início com as bases gratuitas Lite da
DB-IP ([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/), "IP
Geolocation by DB-IP", [db-ip.com](https://db-ip.com)); **Configurações** as
atualiza, ou aceita no lugar delas arquivos MaxMind GeoLite2, IPinfo Lite ou
IPtoASN. Contornos do mapa: [Natural Earth](https://www.naturalearthdata.com).

![Geografia e redes: tráfego remoto por país num mapa-múndi](images/geo.png)

As listas de ameaças são carregadas em **Configurações → Fontes de inteligência**: um arquivo ou texto colado com um endereço, rede ou número de AS (`AS64500`) por linha, ou uma exportação CSV, da qual se toma o primeiro endereço de cada linha. Uma lista aplica-se de imediato aos fluxos que chegam depois e pode ter uma nota e uma data de expiração, após a qual deixa de corresponder. O traffic66 nunca descarrega uma lista. Os **Endereços confiáveis** da mesma página não correspondem a nenhuma lista, como os seus próprios scanners ou servidores DNS. Um arquivo colocado em `<data>/threats/<name>.txt` também é lido no arranque. As ocorrências aparecem em **Ameaças**, com o país/região e a rede (AS) do lado remoto. **Pesquisa retroativa** aplica uma lista aos registos de fluxo dos últimos 30 dias, pelo que também se encontram os contactos anteriores ao carregamento (Enterprise, MSP).

![Ameaças: um host interno enviando dados para um endereço de uma lista de ameaças](images/threats.png)

<a id="8-using-the-web-ui"></a>

## 8. Usando a interface web

Todo valor de toda página é clicável: **Mostrar só isto** / **Excluir isto**
(os filtros valem para todas as páginas), **Ver os registros de fluxo**,
**Ver detalhes** (uma página sobre um host ou serviço), **Dar um nome…**,
**Consultar on-line**, **Copiar**.

| Página | O que mostra |
|---|---|
| Visão geral | Largura de banda atual, tráfego no intervalo, hosts internos e remotos ativos e quanto os fluxos batem com os contadores dos equipamentos; largura de banda por aplicação (total, entrada ou saída) comparada com ontem ou a semana passada; direção do tráfego e protocolos; principais clientes e serviços; detecções; estado da coleta |
| TOP | As 66 maiores conversas, ordenáveis por qualquer coluna, ou agrupadas por aplicação, rede, segmento, equipamento, encapsulamento, VLAN; os 33 maiores interlocutores |
| Detalhes do tráfego | Gráficos de anéis: servidores e seus clientes (ou o inverso), e serviços |
| Caminhos do tráfego | Host → aplicação → país, ou cliente → serviço → servidor, ou por rede |
| Conferência de interfaces | Cada interface ao longo do tempo em comparação com seus contadores; nomes, rótulos, a padrão |
| Registros de fluxo | Os fluxos individuais, ao vivo a cada 5 segundos ou para qualquer intervalo de tempo |
| Detecções, Ameaças | O que precisa de atenção ([abaixo](#findings)); tráfego com endereços listados |
| Geografia e redes | Um mapa-múndi por país, redes (AS) ao longo do tempo |
| Integrações | Envio de detecções a um coletor syslog ([abaixo](#sending-findings-to-a-collector)) e links para outras plataformas; com as licenças Enterprise e MSP |
| Configurações | Abas: **Configurações** (equipamentos, amostragem, perdas, SNMP, bancos de dados), **Inventário** (nomes), **Conta**, **Registro e compra** (número da instalação, licença, logotipo) |
| Análise offline de pcap, Limpeza de dados | Arquivos de captura ([abaixo](#9-offline-pcap-terminal-ui-local-capture)); apagar dados antigos |

Acima das páginas: **Interface** (todas, ou uma interface amostrada; as
páginas de tráfego então mostram só o tráfego que passa por ela), o intervalo
de tempo (15 ou 30 minutos, 1, 6, 12 ou 24 horas, 7 ou 30 dias, ou
personalizado; os botões mostram 15M, 30M, 1H, 6H, 12H, 1D, 1W, 30D: M
minutos, H horas, D dias, W semanas), a atualização automática (a cada 20
segundos a 5 minutos, conforme o intervalo) e **Copiar link** para exatamente
a visão atual. O idioma e o tema de cores (Claro, Preto, Verde-azulado,
Laranja, Meia-noite; o botão passa ao seguinte) ficam no alto do menu, sob o
logotipo, junto com a versão e o estado do registro. Os gráficos terminam onde
os dados estão completos: com NetFlow/IPFIX, tão tarde quanto os equipamentos
exportam (no máximo 2 minutos). Intervalos maiores que 6 horas começam em uma
hora cheia; uma interface em 7 ou 30 dias lê o detalhe dos fluxos, então
demora mais e alcança até onde o detalhe é mantido.

![TOP: as 66 maiores conversas, ordenáveis por qualquer coluna](images/topn.png)

![Detalhes do tráfego: servidores com seus clientes, e serviços com seus servidores, em gráficos de anéis](images/traffic.png)

![Detalhes de um host: as detecções sobre ele, o tráfego, com quem fala, serviços, países e fluxos mais recentes](images/detail.png)

![Caminhos do tráfego: qual host usa qual aplicação para qual país](images/paths.png)

![Visão geral em chinês](images/overview-zh.png)

<a id="findings"></a>

### Detecções

Verificadas a cada 5 minutos sobre os últimos 10; algo que dura uma hora é
uma única detecção que cresce.

| Detecção | Significado |
|---|---|
| Varredura, varredura de portas | Pequenas sondas a muitos hosts em uma porta, ou a muitas portas de um host |
| Tentativa de senhas | Muitas conexões curtas a um serviço de login |
| Movimento lateral | Compartilhamento de arquivos ou administração remota para hosts internos que nunca ofereceram isso antes |
| Envio incomum | 100 MB em 10 minutos para um endereço novo, três vezes o que voltou |
| Inundação | 20.000+ pacotes pequenos/s para um endereço, dez vezes a taxa habitual dele |
| Lista de ameaças | Tráfego com um endereço listado |
| Política de países/regiões | Tráfego com um país/região definido em **Configurações → Fontes de inteligência**; uma ligação vinda de lá conta quando o host interno lhe responde (Enterprise, MSP) |

De dentro da sua rede são de gravidade alta, da internet baixa.
**Resolvido** fecha uma detecção, **Não é problema** a silencia de vez.
Movimento lateral e envios incomuns precisam de um dia de histórico. Através
de amostragem 1:4096, o ataque da demo é encontrado por completo; varreduras
muito pequenas podem se esconder atrás da amostragem.

**Limites de tráfego (Enterprise, MSP).** Acrescente linhas `watch` ao inventário para ser avisado quando uma linha de produto ou um endereço sair dos seus limites: `watch Shop min=20M drop=50% for=10m`, `watch 203.0.113.10 dir=in max=2G`. O nome é uma linha de produto ou um endereço; `max` e `min` são bits por segundo (com k, M ou G); `surge` e `drop` são percentagens acima ou abaixo do mesmo momento de há uma semana; `dir` é `in`, `out` ou `total` (por omissão); `for` é quantos minutos o limite tem de se manter, de 5 a 60 (10 por omissão). Cada limite quebrado é uma deteção (alta para um mínimo ou uma queda, média para um máximo ou um pico), enviada ao coletor como as outras, e quando recupera segue-se uma deteção «de volta aos limites». Nada é dito enquanto não chegar nenhum fluxo. Um pico ou uma queda é avaliado face à mediana da mesma hora nas últimas quatro semanas (é preciso pelo menos uma semana anterior e uma referência de pelo menos 100 kbit/s). Uma deteção indica com quem foi o tráfego (os endereços e portas que mais mudaram), continua a ser uma só enquanto o limite estiver quebrado e só fecha quando o tráfego está dentro com 10 % de margem; a deteção «de volta aos limites» indica a duração e o pico. A guia «Limites de tráfego» da página Integrações mostra o estado de cada regra, sugere limites a partir dos últimos 30 dias e experimenta um limite nos últimos 7 dias (Testar) antes de o adicionar.

![Detecções: cada etapa de um ataque, encontrada através de amostragem sFlow 1:4096](images/findings.png)

<a id="9-offline-pcap-terminal-ui-local-capture"></a>

### Estatísticas de tráfego e contas somente leitura

**Faturamento** mostra todos os objetos de faturamento lado a lado: cartões de resumo (total, entrada, saída, tráfego interno, número de objetos, período anterior), uma tendência e uma tabela agrupada por linha de produto, IP, sub-rede ou todos os objetos, com participação, período anterior, variação e percentil 95 por linha. A janela é hoje, 7 ou 30 dias, este mês, o mês passado ou um intervalo livre; a granularidade é diária ou mensal. As linhas podem ser pesquisadas, ordenadas e abrem seu detalhe diário, a divisão de membros e os extratos congelados. Uma linha de produto são VIPs faturadas juntas: no inventário, `product <nome> vip=203.0.113.10,203.0.113.11` (um endereço pertence a uma só linha). As linhas agrupam por linha de produto, grupo de IP (uma linha `net` do inventário), IP único, sub-rede ou todos os objetos, cinquenta por página. A caixa de consulta abre uma fatura diretamente: um IP único, vários IPs faturados juntos ou uma faixa CIDR; uma escrita quase certa é recusada com a mais próxima que funciona. Um membro de um grupo leva a esse IP único, com migalhas de pão para voltar.

**Exportar** escreve os mesmos números em um arquivo: CSV ou JSON, todo o agrupamento ou um arquivo por grupo em um zip, com um nome de arquivo escolhido — `{object}`, `{group}`, `{month}`, `{date}`, `{from}` e `{to}` são preenchidos, e um nome inutilizável é recusado com uma sugestão. O arquivo leva sua base de contagem (entrada + saída, tráfego interno contado uma vez, registros de fluxo amostrados, janela e completude), para continuar dizendo o que seus números significam fora da página. Um mês terminado também é congelado por linha de produto como **extrato mensal** (números por hora, SHA-256, nunca reescrito), listado sob a tabela para baixar, imprimir e conferir. O faturamento vem com as licenças Enterprise e MSP; também é possível faturar uma sub-rede inteira.

**Preços.** Uma linha de produtos pode levar seu preço na linha de inventário, e a página de Cobrança mostra então valores ao lado dos volumes: acumulado no período, previsão até o fim do período e fatura do período anterior. `product Public web vip=203.0.113.5 billing=95 commit=300Mbps price=3000/Mbps` cobra o percentil 95 das amostras de cinco minutos — os 5% mais altos do mês descartados, cada amostra lendo o maior entre entrada e saída (`dir=max`, o padrão; também `dir=in`, `dir=out`, `dir=sum`) — com o compromisso como piso sempre cobrado. `product Shop vip=203.0.113.10 billing=volume included=1TB price=10/GB` cobra o volume total (`dir` é entrada+saída por padrão), o volume incluído grátis e o resto por GB. `tiers=10TB:10,50TB:8,*:6` (volume) ou `tiers=100Mbps:3000,*:2000` (95) precifica o excedente em faixas em vez de um preço único. `pool All services members=Shop,Public_web billing=95 commit=500Mbps price=2500/Mbps` cobra várias linhas de produtos e endereços isolados como um só: as amostras são primeiro fundidas, depois o valor é tomado, e o compromisso ou o volume incluído é compartilhado; um nome de membro escreve um espaço como `_`, e as linhas membro não mostram valor próprio, nada é cobrado duas vezes. `currency ¥` (ou `currency $ 2`) diz como os valores são escritos; iene sem decimais é o padrão. Amostras de cinco minutos são guardadas só para objetos com preço, por 13 meses; uma linha sem campos de cobrança mostra volumes e seu percentil 95, e nenhum valor é adivinhado.

**Cobrança de clientes.** A página Cobrança de clientes (na navegação, com as licenças Enterprise e MSP) cobra os clientes por contrato. Um cliente tem uma moeda, uma alíquota de imposto e um fuso horário; um contrato nomeia os produtos que cobra, seu início e seu fim, o dia em que um ciclo começa e suas linhas: uma medida (percentil 95, pico, média ou volume total), uma direção, uma unidade, um mínimo, faixas de preço, taxas fixas e descontos. Um ciclo pode ser pré-visualizado enquanto corre. Depois de encerrado, ele é congelado: a fatura, com as medições que a sustentam, é escrita uma só vez com um SHA-256 e nunca muda; uma correção é uma nova versão, uma retirada um cancelamento, ambos com um motivo. Uma fatura que se apoia em medições incompletas só é congelada a pedido, com um motivo que fica com ela. O registro de auditoria encadeia cada alteração, e a página verifica a cadeia e cada arquivo. As faturas são exportadas como CSV ou JSON e impressas como uma página A4. Tudo fica na pasta `billing` do diretório de dados e entra em um backup.

**Custo upstream.** Os administradores veem na mesma página uma segunda fileira de abas para o que a banda custa: **Fornecedores**, **Links**, **Contratos de custo**, **Extratos**, **Margem** e um registro de **Auditoria** próprio. Um link é uma interface de um dispositivo — a porta de um provedor upstream, uma porta de ponto de troca. Um contrato de fornecedor nomeia links onde um contrato de cliente nomeia produtos, e é precificado pelas mesmas regras (medida, sentido, mínimo, faixas, tarifas, descontos) a partir das taxas medidas do link; seus ciclos são pré-visualizados, congelados, corrigidos e anulados como faturas, e um congelado mostra um gráfico das taxas medidas com a marca do percentil. Para isso, os contadores de interface são guardados por 13 meses como taxas de 5 minutos; um intervalo de 5 minutos que os contadores cobriram por menos da metade (a coleta parou, um contador zerou) não é usado como medição. **Faturas do fornecedor:** a fatura que o fornecedor enviou para um ciclo pode ser registrada ao lado da calculada aqui, e a diferença aparece em valor e em porcentagem (verde abaixo de 1%, âmbar abaixo de 5%). **Margem** recebe um dia e, para cada ciclo de contrato que o contém, compara a receita dos clientes com o custo dos fornecedores; o custo é dividido entre os clientes pelo tráfego que cada um levou, e o custo que nenhum tráfego de cliente levou aparece como não alocado. Os valores são somados na moeda do primeiro fornecedor; um valor em outra moeda é listado à parte, sem conversão. Tudo fica na pasta `cost` do diretório de dados e entra no backup; como a cobrança de clientes, exige a licença Enterprise ou MSP.

Em **Integrações**, o administrador pode dar a uma área de negócio uma conta somente leitura vinculada a uma VIP ou linha de produto. Ela entra como qualquer conta, mas só vê as estatísticas de tráfego desse objeto: janela de no máximo 14 dias, no máximo 60 consultas por minuto, nenhuma outra página e nenhuma alteração. Não pode trocar a própria senha; o administrador a redefine. Pode exportar seus próprios números e baixar os extratos congelados da sua linha; o servidor limita cada resposta ao objeto vinculado, qualquer que seja o agrupamento pedido.

## 9. Pcap offline, interface de terminal, captura local

**Análise offline de pcap** mostra capturas de pacotes (pcap, pcapng) com as
mesmas páginas, separadas dos dados ao vivo: `traffic66 a.pcap b.pcapng`
inicia em 127.0.0.1 e abre o navegador (até 3 arquivos, 3 GB; Ctrl+C apaga
os dados importados), ou envie até 3 arquivos de 50 MB nessa página. Um
arquivo é analisado por vez, cada um em seu próprio banco de dados:
**Analisar** na linha de um arquivo o mostra em todas as páginas, e a barra
no topo troca para outro. Ela trabalha com fluxos, não com o conteúdo dos
pacotes.

![Análise offline: arquivos de captura com pacotes, fluxos e período](images/sandbox.png)

**Interface de terminal**: `traffic66 tui` na máquina do traffic66, ou
`TRAFFIC66_PASSWORD=… traffic66 tui -server http://192.0.2.50:8066 -user admin`.
Três páginas: **1 Top** (clientes, servidores, aplicações, portas, redes (AS) e países/regiões por taxa; ← → alterna, Enter abre ações), **2 Interfaces** (taxa, uso e conciliação por dispositivo e interface, com a amostragem e a perda de cada dispositivo; Enter expande a tendência e os principais hosts/aplicações) e **3 Pesquisa** (registros de fluxo para filtros como `ip:10.0.0.5 net:10.0.0.0/8 asn:13335 port:443 cc:US dev:192.0.2.1`). Teclas: `/` filtro, Backspace/`c` remover/limpar, `t` período (5 min a 24 horas), `u` bits/s, bytes ou pacotes/s, `p` pausa, `+`/`-` intervalo de atualização, `w` abre a mesma vista no navegador, `?` ajuda, `q` sair; `-lang` escolhe o idioma e `NO_COLOR` desliga as cores.

![Interface de terminal: Top](images/tui-top.png)

![Interface de terminal: interfaces](images/tui-interfaces.png)

**Captura local** gera fluxos a partir de uma interface local, de
preferência uma porta ligada à porta espelho de um switch:
`traffic66 interfaces` as lista, `-capture eth1` captura. No Windows:

```
traffic66.exe interfaces          # list the network cards: name, number, address
traffic66.exe -capture Wi-Fi      # capture on the wireless card (or by number: -capture 2)
```

O Linux precisa de root ou `setcap cap_net_raw,cap_net_admin+ep`, o macOS de
root, o Windows do [Npcap](https://npcap.com). Os fluxos capturados vêm do
equipamento `127.0.0.1`. A captura local não tem interfaces nem contadores
do equipamento, então a **Conferência de interfaces** não tem nada a
comparar para ela.

<a id="sending-findings-to-a-collector"></a>

### Enviar achados a um coletor

Uma instalação com licença Enterprise ou MSP pode enviar cada achado a um coletor syslog assim que ele é visto pela primeira vez:

```
traffic66 serve -syslog siem.example.com:514 -syslog-format cef
```

`-syslog-transport` é `udp`, `tcp` ou `tls`; `-syslog-min-sev` é a menor gravidade que vale enviar; `-syslog-url https://traffic66.example.com` põe em cada mensagem um link para o achado. `-syslog-ascii` escapa tudo o que não é ASCII, para coletores que estragam UTF-8.

O formato é uma escolha, porque o que é lido sozinho depende do que você já usa:

| `-syslog-format` | lido sem escrever um parser por |
|---|---|
| `cef` (padrão) | ArcSight, QRadar, Splunk, Graylog, Elastic, Wazuh |
| `leef` | QRadar, nativamente |
| `json` | Elastic e Splunk — os nomes seguem o Elastic Common Schema |
| `text` | uma pessoa |

O envelope é RFC 5424 em qualquer caso e leva o id do achado, seu tipo e a taxa de amostragem mesmo quando o corpo é texto simples.

Três coisas fazem valer a pena contar este fluxo, e não só lê-lo. O tipo de evento (`scan`, `brute`, `exfil` …) é uma palavra fixa que nunca muda com a redação ou a tradução, então um painel agrupado por ele não quebra quando uma frase é melhorada. Um achado é **um** evento com um id, enviado quando é visto pela primeira vez e não a cada passada de detecção; uma noite de tentativas de senha é um incidente, não quarenta. E a taxa de amostragem segue em cada mensagem: o traffic66 detecta sobre dados amostrados, então bytes e pacotes são estimativas, e um coletor que os soma sem saber disso produz um número que ninguém consegue defender.

<a id="10-options-and-data"></a>

## 10. Opções e dados

`traffic66 -h` lista tudo. As mais usadas:

| Opção | Padrão | |
|---|---|---|
| `-data` | `traffic66-data` ao lado do programa | diretório de dados |
| `-addr` | `:8066` | interface web; `127.0.0.1:8066` só para esta máquina |
| `-listen` | `sflow=:6343,netflow=:2055,ipfix=:4739` | coletores UDP; vazio desativa |
| `-retention-days` | `7` | dias de detalhe de fluxo; os resumos são mantidos por 180 dias |
| `-min-free` | `auto` | espaço livre mantido no disco de dados; abaixo dele os arquivos de fluxo mais antigos são removidos antes (os resumos ficam); `0` desativa |
| `-memory` | `0.10` | fração da RAM para o cache do banco de dados |
| `-sampling-wait` | `5m` | quanto tempo os registros esperam por uma taxa de amostragem |
| `-capture` | | interface local (repetível) |
| `-no-dns` | | sem consultas reversas |

O diretório de dados guarda `raw/` (detalhe, um arquivo por hora),
`traffic66.duckdb` (resumos e contadores), `password`, `inventory.txt`,
`license.json`, seu logotipo e bancos de dados. Para fazer backup use `traffic66 backup` e para restaurar
`traffic66 restore` (veja §12); para atualizar, substitua o arquivo do programa.
**Limpeza de dados** apaga dados com mais de 7–120 dias, ou todos.
A limpeza remove apenas os dados de fluxo: os números de faturamento e as
amostras do custo upstream são mantidos.

<a id="device-locations"></a>

### Localização dos equipamentos

Uma aba da página de inventário. Um retrato de onde vêm os fluxos: para cada equipamento que envia fluxos, a sala e o rack onde ele está e, para cada porta, a operadora e o ID de circuito para onde ela sai. Equipamentos e portas aparecem sozinhos a partir dos fluxos; clique em Editar para preencher a sala e o rack do equipamento e a operadora e o circuito de cada porta num só formulário. É preenchido uma vez e guardado em `inventory.txt` junto aos nomes (`device 192.0.2.1 Core router room=Room_1 rack=A03`, `iface 192.0.2.1 3 Uplink isp=China_Telecom circuit=SH-12345`; um espaço é escrito `_`). Nada é consultado com isso. Todos que entram veem; o administrador edita.

<a id="licence"></a>

### Licença

Código-fonte disponível sob duas licenças padrão ([LICENSING.md](../LICENSING.md)): a [PolyForm Noncommercial License 1.0.0](../LICENSE.md) para uso não comercial (pessoal, escolas, organizações beneficentes, pesquisa, governo) e a [PolyForm Free Trial License 1.0.0](../LICENSE-FREE-TRIAL.md) para avaliação por uma empresa durante menos de 32 dias. Qualquer outro uso, incluindo o uso em produção por uma empresa, exige uma licença comercial. Nada é desligado, nunca. O rodapé de cada página mostra o número de instalação; envie-o ao autor e coloque o `license.json` que receber de volta no diretório de dados. Contato: <route66traffic66@gmail.com>.

Um administrador também pode instalá-la pela página: **Configurações →
Registro e compra**, cole o conteúdo de `license.json` ou escolha o arquivo e
clique em **Instalar**. Ela é verificada antes de qualquer gravação; uma
licença recusada diz o motivo.

<a id="11-security-troubleshooting"></a>

**Edições.** Standard tira a marca de avaliação e torna legal o uso em produção; além disso, permite 10 contas. Enterprise acrescenta as páginas Detecções, Estatísticas de tráfego, Verificação de interfaces e Inventário, além de contas somente leitura, gráficos incorporados, um logotipo próprio, saída syslog e entrada com LDAP / AD. MSP acrescenta a marca branca. Contas web locais: 3 sem registro, 10 com Standard e sem limite com Enterprise e MSP; as contas só de leitura e os inícios de sessão LDAP / AD não contam.

**Marca branca.** Com uma licença que a inclui (MSP, ou adicionada a outra), um administrador pode definir o nome do produto e o endereço de ajuda do cliente em **Registro e compra → Marca branca**. Todos exceto os administradores passam a ver esse nome em vez de traffic66 — nas páginas, no título do navegador, nos gráficos incorporados e nos nomes dos arquivos exportados — e deixam de ver a versão, a licença e este manual. O programa, as opções, os arquivos, o log e os nomes das métricas mantêm os seus.

## 11. Segurança e solução de problemas

Atrás de um proxy reverso, veja [Proxy reverso](#reverse-proxy).

A interface web usa HTTP puro: em redes não confiáveis, use
`-addr 127.0.0.1:8066` atrás de um proxy TLS (`caddy reverse-proxy --from traffic66.example.com --to
127.0.0.1:8066`) ou de um túnel SSH. Libere as portas UDP apenas para os
seus equipamentos. As communities SNMP ficam gravadas em texto puro; use
communities somente leitura.

O HTTPS também pode ser ligado na página: **Configurações → Certificado SSL**. Um certificado autoassinado (criado aqui, válido por um ano, renovado sozinho) e um certificado enviado são gratuitos em toda instalação; os certificados automáticos Let's Encrypt são um recurso de registro. A mesma porta passa a responder HTTP e HTTPS, e o HTTP pode ser redirecionado para HTTPS. Os certificados automáticos precisam que este servidor seja alcançável pela internet pública: o domínio deve apontar para ele e as portas 80 e 443 devem chegar a ele (encaminhe-as se estiver atrás de NAT) — sem isso a autoridade não consegue verificar o domínio, então use um certificado autoassinado ou enviado. Desligar o HTTPS na página remove o certificado e a chave guardados. Com as opções `-tls`, elas vencem e a página só mostra o certificado em uso. Uma instalação nova começa com HTTPS e um certificado autoassinado; mude para HTTP em texto simples em Definições → Certificado SSL, ou inicie com `-http` para forçar texto simples nessa execução. Uma instalação existente mantém o modo atual ao atualizar.

| Sintoma | Solução |
|---|---|
| "waiting for the sampling rate" | Exporte as opções do sampler, ou `unsampled` na linha do equipamento |
| Abaixo dos contadores | Interfaces não amostradas, perdas ou um timeout ativo acima de 60 s |
| Acima dos contadores | O mesmo tráfego amostrado em duas interfaces ou dois equipamentos |
| Esqueci a senha | `traffic66 passwd` na máquina do traffic66 |
| `Conflicting lock is held` | Outro traffic66 usa este diretório de dados |
| `address already in use` | Escolha outras portas com `-addr` ou `-listen` |
| Windows: "O Windows protegeu o computador" | **Mais informações** → **Executar assim mesmo** |

Compilar a partir do código-fonte: Go 1.26 e um compilador C, depois `CGO_ENABLED=1 go build ./cmd/traffic66`.

<a id="12-install-upgrade-reverse-proxy-monitoring"></a>

## 12. Instalação, atualização, proxy reverso, monitoramento

Como conferir um download, atualizar sem perder dados, colocar o traffic66 atrás do nginx, Caddy ou Traefik e acompanhá-lo com o Prometheus.

<a id="verify-a-download"></a>

### Conferir um download

Toda versão traz um arquivo `SHA256SUMS`, uma lista do software incluído (`traffic66-sbom.cdx.json`, CycloneDX) e um atestado de procedência do GitHub Actions, que prova que o arquivo foi compilado a partir do código deste repositório. Na pasta dos downloads:

```
sha256sum -c SHA256SUMS --ignore-missing          # Linux
shasum -a 256 -c SHA256SUMS --ignore-missing      # macOS
gh attestation verify traffic66-linux-amd64.tar.gz -R githubflyideas/traffic66
```

Windows (PowerShell): `Get-FileHash traffic66-windows-amd64.zip` mostra o hash; ele deve ser igual à linha desse arquivo em `SHA256SUMS`. `gh attestation verify` precisa do GitHub CLI e é opcional.

<a id="upgrade-and-roll-back"></a>

### Atualizar e voltar atrás

Pare o traffic66, faça uma cópia de segurança do diretório de dados, substitua o programa e inicie de novo. Como serviço Linux:

```
systemctl stop traffic66
/opt/traffic66/traffic66 backup -data /opt/traffic66/traffic66-data -out /opt/traffic66/backup-before-upgrade.tar.gz
tar xzf traffic66-linux-amd64.tar.gz && cp traffic66-linux-amd64/traffic66 /opt/traffic66/
systemctl start traffic66
```

**Cópia de segurança.** Com o traffic66 parado, `traffic66 backup` grava o diretório de dados como um único `.tar.gz` com um SHA-256 por arquivo e o lê de volta antes de guardá-lo. `-no-raw` deixa de fora o detalhe dos fluxos, a maior parte do tamanho; os resumos, e com eles os totais passados e os números de faturamento, ficam no banco de dados. `traffic66 restore -check ARQUIVO` verifica uma cópia a qualquer momento. `traffic66 restore ARQUIVO` (Adicione `-data DIRETÓRIO` só se usar um diretório de dados personalizado) restaura-a num diretório vazio; com `-force`, um diretório com conteúdo é posto de lado, nunca apagado. Guarde as cópias noutro disco ou noutra máquina.

Para voltar atrás, pare o traffic66 e reponha o programa antigo e restaure a cópia de segurança. Uma versão nunca adivinha dados gravados num formato mais novo: ela para com uma mensagem que diz qual versão os gravou. Inicie-a com outro diretório `-data` ou volte à versão mais nova. Cada início registra no log quando os dados foram gravados por último por outra versão.

Após uma queda de energia ou `kill -9`, o início seguinte refaz os resumos das últimas horas a partir do detalhe dos fluxos, de modo que as visões de 24 horas ou mais não perdem nada, e registra isso no log.

<a id="reverse-proxy"></a>

### Docker

O traffic66 não precisa de contêiner, mas é possível fazer um: `tools/docker/Dockerfile`, no código-fonte, cria uma imagem a partir de um arquivo oficial da versão, conferido com o `SHA256SUMS` dessa versão antes de ser usado. A imagem contém apenas o arquivo do programa e o executa com um usuário sem privilégios; o diretório de dados é o volume montado em `/data`.

```
docker build --build-arg VERSION=2.29.0 -t traffic66:2.29.0 tools/docker
docker run -d --name traffic66 --restart unless-stopped --network host \
  -v traffic66-data:/data traffic66:2.29.0
docker logs traffic66        # o primeiro login e a impressão digital do certificado
```

No Linux, use `--network host`. O traffic66 distingue os exportadores pelo endereço de onde vêm os pacotes, e a publicação de portas pode escondê-lo atrás de um endereço do próprio Docker (o Docker Desktop no macOS e no Windows sempre faz isso). Onde a rede do host não puder ser usada, publique as portas (`-p 8066:8066 -p 2055:2055/udp -p 6343:6343/udp -p 4739:4739/udp`) e confira que cada exportador aparece com o próprio endereço. As opções vão depois do nome da imagem, como depois de `traffic66 serve` (`… traffic66:2.29.0 -addr 127.0.0.1:8066`); `TRAFFIC66_PASSWORD` e as variáveis `AWS_` são passadas com `-e`. Os outros comandos rodam num segundo contêiner no mesmo volume:

```
docker run --rm -it -v traffic66-data:/data --entrypoint /usr/local/bin/traffic66 traffic66:2.29.0 passwd -data /data
```

`backup` e `restore` exigem o traffic66 parado (antes `docker stop traffic66`). Para atualizar, crie a imagem da nova versão e inicie com ela um novo contêiner no mesmo volume. Se os downloads das versões tiverem um espelho, `--build-arg RELEASES=https://mirror.example.com/traffic66` os busca lá (os mesmos arquivos em `v2.29.0/`); as somas de verificação são conferidas do mesmo jeito. `GET /healthz` responde 200 enquanto o banco de dados responde, para a sonda de um orquestrador.

### Proxy reverso

O traffic66 recusa entradas e alterações vindas de uma página cujo endereço não corresponde ao que o traffic66 vê; assim, outro site não pode agir em seu nome. Atrás de um proxy reverso, faça o proxy repassar o nome de host do navegador (cabeçalho `Host`, `X-Forwarded-Host` ou `Forwarded`), ou informe ao traffic66 seu endereço público:

```
traffic66 serve -addr 127.0.0.1:8066 -public-url https://traffic66.example.com
```

A porta padrão (`:443` para https, `:80` para http) pode ser escrita ou omitida. O traffic66 deve ficar na raiz do seu nome de host, não sob um caminho como `/traffic66/`. Quando um pedido é recusado por esse motivo, a página de entrada e as demais dizem isso, em vez de "senha incorreta". Deixe a interface web só nesta máquina (`-addr 127.0.0.1:8066`), para que seja acessada apenas pelo proxy.

O esquema é repassado da mesma forma. Um proxy que encerra o HTTPS e repassa em HTTP sem criptografia informa isso com `X-Forwarded-Proto: https`; o traffic66 então marca o cookie de sessão como Secure, envia HSTS quando o certificado é confiável e deixa a requisição passar quando o «HTTPS estrito» (Configurações → Certificado SSL) está ligado. Esse cabeçalho só é aceito de um proxy na mesma máquina (um endereço de loopback como `127.0.0.1`) e dos listados em `-trusted-proxies`, e de nenhum outro par. Um proxy em outra máquina, portanto, deve ser listado ali.

**nginx** (o padrão `proxy_set_header Host $proxy_host;` envia o endereço interno, então defina-o):

```
server {
    listen 443 ssl;
    server_name traffic66.example.com;
    ssl_certificate     /etc/ssl/traffic66.crt;
    ssl_certificate_key /etc/ssl/traffic66.key;
    client_max_body_size 200m;
    location / {
        proxy_pass http://127.0.0.1:8066;
        proxy_set_header Host $http_host;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

**Caddy** repassa o nome de host sozinho e obtém um certificado para ele:

```
traffic66.example.com {
    reverse_proxy 127.0.0.1:8066
}
```

**Traefik** repassa o nome de host sozinho (`passHostHeader` vem ativado); configuração dinâmica para o provedor de arquivos:

```
http:
  routers:
    traffic66:
      rule: Host(`traffic66.example.com`)
      entryPoints: [websecure]
      tls: {}
      service: traffic66
  services:
    traffic66:
      loadBalancer:
        servers:
          - url: http://127.0.0.1:8066
```

<a id="monitoring"></a>

### Monitoramento

`/metrics` fornece o estado do próprio traffic66 no formato Prometheus: registros recebidos, recusados e descartados, datagramas por porta de coleta, erros de gravação e uso de disco. Como o resto da interface web, exige entrada; dê ao Prometheus um usuário próprio (`traffic66 passwd -user prometheus`) e a senha dele:

```
scrape_configs:
  - job_name: traffic66
    scheme: https
    basic_auth:
      username: prometheus
      password: '…'
    static_configs:
      - targets: ['traffic66.example.com']
```

<a id="command-line-help"></a>

### Ajuda na linha de comando

`traffic66 help` lista os comandos; `traffic66 help <comando>` ou `traffic66 <comando> -h` mostra as opções de um comando com exemplos.

```
traffic66 help
traffic66 help serve
traffic66 help pcap
```
