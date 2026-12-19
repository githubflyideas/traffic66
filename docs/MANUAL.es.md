[English](MANUAL.md) | [中文](MANUAL.zh.md) | [हिन्दी](MANUAL.hi.md) | **Español** | [العربية](MANUAL.ar.md) | [Français](MANUAL.fr.md) | [বাংলা](MANUAL.bn.md) | [Português](MANUAL.pt.md) | [Bahasa Indonesia](MANUAL.id.md) | [اردو](MANUAL.ur.md) | [Русский](MANUAL.ru.md) | [Deutsch](MANUAL.de.md) | [日本語](MANUAL.ja.md) | [Tiếng Việt](MANUAL.vi.md) | [한국어](MANUAL.ko.md) | [繁體中文](MANUAL.zh-tw.md)

# traffic66 — colector y analizador de tráfico NetFlow, sFlow e IPFIX

Análisis de flujos sFlow, NetFlow e IPFIX en un solo programa: quién consume
el ancho de banda, adónde va el tráfico y si las cifras cuadran con los
contadores de interfaz de los propios equipos, en una interfaz web y en una
interfaz de terminal.

Una alternativa autoalojada a ntopng, ElastiFlow, pmacct con Grafana o los
módulos de flujos de PRTG y SolarWinds NTA, para monitorización de red
(network monitoring), monitorización del ancho de banda
(bandwidth monitoring), principales consumidores (top talkers), detección de
DDoS y escaneos y análisis de pcap, sin Elasticsearch, Kafka ni una base de
datos aparte.

- Un solo ejecutable para Windows, Linux y macOS; sin base de datos que instalar, funciona sin conexión.
- Sus datos de tráfico se quedan en su propio servidor: sin telemetría, nada se envía a nosotros ni a ninguna nube. traffic66 solo se conecta adonde usted lo configure (su resolvedor DNS, SNMP a sus equipos, su servidor syslog o LDAP) o cuando pulsa actualizar la base de datos geográfica.
- sFlow v5, NetFlow v5/v9 e IPFIX en cualquier puerto UDP, o captura local desde una interfaz.
- Contrasta sus cifras con los contadores de interfaz (sFlow o SNMP) y explica por qué difieren.
- Detecta escaneos, adivinación de contraseñas, movimiento lateral, subidas inusuales, inundaciones y tráfico de listas de amenazas, también a través del muestreo.
- `traffic66 capture.pcap` analiza capturas de paquetes sin configurar nada.
- 16 idiomas. Gratis para uso no comercial; una empresa puede evaluarlo menos de 32 días y después necesita una licencia comercial ([licencia](#licence)).

![Resumen: hallazgos abiertos, ancho de banda por aplicación frente a la misma hora de ayer, principales clientes y servicios](images/overview.png)

<sub>Todas las capturas de pantalla proceden de `traffic66 demo`, una red de empresa simulada.</sub>

<a id="contents"></a>

## Contenido

1. [Inicio rápido](#1-quick-start)
2. [Ejemplos](#2-examples)
3. [Usuarios y contraseñas](#3-users-and-passwords)
4. [Enviar flujos desde los equipos](#4-send-flows-from-your-devices)
5. [Comprobar que llegan los flujos](#5-check-that-flows-arrive)
6. [Interfaces y contadores](#6-interfaces-and-counters)
7. [Nombres, países y listas de amenazas](#7-names-countries-and-threat-lists)
8. [Uso de la interfaz web](#8-using-the-web-ui)
9. [Análisis offline de pcap, interfaz de terminal, captura local](#9-offline-pcap-terminal-ui-local-capture)
10. [Opciones y datos](#10-options-and-data)
11. [Seguridad y solución de problemas](#11-security-troubleshooting)
12. [Instalación, actualización, proxy inverso, monitorización](#12-install-upgrade-reverse-proxy-monitoring)

<a id="1-quick-start"></a>

<a id="1-try-the-demo"></a>

## 1. Inicio rápido

1. Descargue el archivo para su sistema: [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. Descomprímalo y ejecute el programa:

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows: descomprima `traffic66-windows-amd64.zip` y ejecute `traffic66.exe`. Con doble clic, se ejecuta tras un icono del área de notificación: el navegador se abre en la interfaz web, el registro va a `traffic66.log` en el directorio de datos, y **Salir** en el menú del icono lo detiene limpiamente. Iniciado desde una terminal, se ejecuta en esa terminal y Ctrl+C lo detiene.

macOS: primero ejecute `xattr -dr com.apple.quarantine .` en la carpeta.

Después:

- Interfaz web: `http://<IP del servidor>:8066`. Escucha en todas las interfaces de red.
- Inicio de sesión: usuario `admin`, contraseña `traffic66`. El primer inicio de sesión obliga a poner una contraseña nueva.
- Haga que sus equipos envíen a la IP del servidor: sFlow UDP 6343, NetFlow v5/v9 UDP 2055, IPFIX UDP 4739 (todas las interfaces; cada puerto acepta todos los protocolos).
- **Linux, opcional:** no hace falta ningún cambio en el sistema para empezar. Si más adelante `netstat -su` muestra errores de búfer de recepción que crecen con carga, subir `net.core.rmem_max` puede ayudar; la orden está en el ejemplo de servicio de Linux más abajo.

<a id="2-examples"></a>

<a id="2-install"></a>

## 2. Ejemplos

<a id="command-cheat-sheet"></a>

### Chuleta de comandos

| Tarea | Comando |
|---|---|
| Recoger sFlow 6343, NetFlow v5/v9 2055, IPFIX 4739 (por defecto) | `./traffic66` |
| Solo sFlow, UDP 6343 | `./traffic66 -listen sflow=:6343` |
| Solo NetFlow v5/v9 en 2055 e IPFIX en 4739 | `./traffic66 -listen netflow=:2055,ipfix=:4739` |
| Otros puertos UDP | `./traffic66 -listen netflow=:9995,sflow=:6344` |
| Colectores en una sola IP | `./traffic66 -listen sflow=10.0.0.5:6343,netflow=10.0.0.5:2055,ipfix=10.0.0.5:4739` |
| Interfaz web en una IP y puerto | `./traffic66 -addr 10.0.0.5:8080` |
| Interfaz web solo en esta máquina | `./traffic66 -addr 127.0.0.1:8066` |
| Interfaz web por HTTPS | activado por defecto en una instalación nueva; `./traffic66 -tls` lo fuerza |
| Interfaz web por HTTP simple | `./traffic66 -http` |
| Directorio de datos | `./traffic66 -data /var/lib/traffic66` |
| Guardar 7 días de detalle | `./traffic66 -retention-days 7` |
| Memoria: 20 % de la RAM para la base de datos | `./traffic66 -memory 0.20` |
| Listar tarjetas de red para captura local | `./traffic66 interfaces` |
| Capturar la tarjeta de red local (Linux) | `sudo ./traffic66 -capture eth0 -listen ""` |
| Capturar la tarjeta de red local (macOS) | `sudo ./traffic66 -capture en0 -listen ""` |
| Capturar la tarjeta de red local (Windows, requiere Npcap) | `.\traffic66.exe -capture Wi-Fi -listen ""` |
| Fijar o restablecer la contraseña de admin (añada -data DIR si lo usa) | `./traffic66 passwd` |
| Contraseña aleatoria para admin, mostrada | `./traffic66 passwd -generate` |
| Añadir un usuario o cambiar su contraseña | `./traffic66 passwd -user alice` |
| Listar usuarios | `./traffic66 passwd -list` |
| Contraseña solo para esta ejecución (scripts, contenedores) | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66` |
| Interfaz de terminal en la máquina de traffic66 | `./traffic66 tui` |
| Interfaz de terminal a un servidor remoto | `TRAFFIC66_PASSWORD='S3cret-pass' ./traffic66 tui -server http://192.0.2.50:8066 -user admin` |
| Idioma de la interfaz de terminal | `./traffic66 tui -lang ja` |
| Analizar un archivo de captura | `./traffic66 capture.pcap` |
| Enviar flujos de prueba a un colector | `./traffic66 simulate -to 192.0.2.50` |
| Demo con equipos simulados | `./traffic66 demo` |
| Todas las opciones | `./traffic66 serve -h` |

Idioma de la interfaz web: al pie del menú (sin opción). El resto: `traffic66 serve -h`.

<a id="device-configuration"></a>

### Configuración de equipos

`192.0.2.50` es traffic66, `192.0.2.1` el equipo; tiempos de espera y tasas de muestreo: [sección 4](#4-send-flows-from-your-devices).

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

### Abrir el cortafuegos

```
sudo firewall-cmd --permanent --add-port={6343,2055,4739}/udp --add-port=8066/tcp && sudo firewall-cmd --reload   # RHEL, Fedora
sudo ufw allow proto udp to any port 6343,2055,4739 && sudo ufw allow 8066/tcp                          # Ubuntu, Debian
New-NetFirewallRule -DisplayName traffic66 -Direction Inbound -Protocol UDP -LocalPort 6343,2055,4739 -Action Allow   # Windows
New-NetFirewallRule -DisplayName traffic66-web -Direction Inbound -Protocol TCP -LocalPort 8066 -Action Allow
```

Permita los puertos del colector solo desde los dispositivos que exportan a este servidor.

El colector mantiene una cantidad acotada de estado. Entre todos los exportadores NetFlow e IPFIX juntos guarda como máximo 100 000 plantillas, 1 048 576 campos de plantilla y 32 MB de conjuntos de datos que esperan su plantilla, y como máximo 250 000 registros que esperan una tasa de muestreo; una sesión de exportador guarda como máximo 512 plantillas, y una dirección de origen puede abrir como máximo 256 dominios de observación. La tabla admite 10 000 exportadores (agentes sFlow: 10 000, como máximo 1 024 desde una misma dirección de origen). Cuando está llena, un exportador que no ha entregado ningún registro cede su lugar a uno nuevo, y lo mismo hace uno que lleva más de 10 minutos en silencio. Los exportadores que entregan registros conservan su lugar.

### Interfaz web solo en esta máquina, por SSH

```
./traffic66 -addr 127.0.0.1:8066                 # on the server
ssh -L 8066:127.0.0.1:8066 user@192.0.2.50        # on your PC, then open http://127.0.0.1:8066
```

### Como servicio: Linux (systemd)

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

La sugerencia sobre el búfer de recepción del [Inicio rápido](#1-quick-start) vale también aquí: sin ella, el núcleo puede descartar datagramas de flujo bajo carga:

```
echo 'net.core.rmem_max=16777216' | sudo tee /etc/sysctl.d/90-traffic66.conf && sudo sysctl --system
sysctl net.core.rmem_max   # should print 16777216
sudo systemctl daemon-reload && sudo systemctl enable --now traffic66
journalctl -u traffic66 -f
```

### Como servicio: Windows

```
New-Service -Name traffic66 -DisplayName traffic66 -StartupType Automatic `
  -BinaryPathName '"C:\traffic66\traffic66.exe" -data C:\traffic66\traffic66-data'
sc.exe failure traffic66 reset= 86400 actions= restart/60000/restart/60000/restart/60000
Start-Service traffic66
```

traffic66 se ejecuta como servicio de Windows: `Stop-Service traffic66` y el apagado de Windows lo detienen limpiamente, y el registro va a `traffic66.log` en el directorio de datos. Una instalación configurada antes como tarea programada sigue funcionando, pero detener la tarea termina el programa en el acto; para cambiar, ejecute `Unregister-ScheduledTask -TaskName traffic66` y después las líneas de arriba.

### Como servicio: macOS

Descomprima en `/usr/local/traffic66`, quite el atributo de cuarentena, ejecute `traffic66 passwd -data "/Library/Application Support/traffic66"` y arránquelo con un LaunchDaemon cuyos `ProgramArguments` sean el programa, `-data` y ese directorio, con `RunAtLoad` y `KeepAlive`.

<a id="3-users-and-passwords"></a>

## 3. Usuarios y contraseñas

Una instalación nueva se entra como `admin` / `traffic66`, y el primer
inicio de sesión pide una contraseña nueva antes de mostrar nada más (la
demo mantiene `traffic66`). Después, **Cuenta**, al pie del menú, cambia su
contraseña; el administrador (`admin`) también añade y elimina usuarios y
restablece sus contraseñas allí. También se puede iniciar sesión con LDAP / Active
Directory ([más abajo](#inicio-de-sesión-con-ldap--active-directory)).

Los usuarios se guardan como hashes con sal en `password` dentro del
directorio de datos. Lo mismo puede hacerse en la máquina de traffic66 con un
solo comando (añada `-data …` si traffic66 se ejecuta con esa opción):

| Para | Comando |
|---|---|
| Cambiar la contraseña de `admin` | `traffic66 passwd` |
| Añadir el usuario `alice`, o cambiar su contraseña | `traffic66 passwd -user alice` |
| Eliminar el usuario `alice` | `traffic66 passwd -user alice -delete` |
| Listar los usuarios | `traffic66 passwd -list` |

Los cambios se aplican al momento. Salvo la gestión de usuarios, todos los
usuarios tienen los mismos derechos. Para scripts y contenedores, `TRAFFIC66_PASSWORD=…` (o `-password`) acepta en esa ejecución solo `-user`
con esa contraseña; las cuentas del archivo de contraseñas quedan intactas pero
no se usan, y los usuarios y contraseñas no se pueden cambiar desde la interfaz
web ni con `/api/users` (responden `409 accounts_fixed`). Cinco contraseñas erróneas en un minuto bloquean la
dirección durante un minuto.

La opción `-password` hace lo mismo para una ejecución, pero está obsoleta: una contraseña en la línea de comandos se ve en la lista de procesos, así que use `TRAFFIC66_PASSWORD` o el archivo de contraseñas. Lo mismo vale para `traffic66 tui -password`.

<a id="4-send-flows-from-your-devices"></a>

### Inicio de sesión con LDAP / Active Directory

Las instalaciones con licencia Enterprise o MSP pueden dejar que cada persona entre con su cuenta del directorio. Se configura como `admin` en **Configuración → Autenticación externa**, o en la línea de órdenes:

```
# Active Directory
TRAFFIC66_LDAP_PASSWORD='…' traffic66 serve \
  -ldap ldaps://dc1.corp.example \
  -ldap-bind-dn "CN=svc-traffic66,OU=Service,DC=corp,DC=example" \
  -ldap-base "DC=corp,DC=example" \
  -ldap-group "CN=NetOps,OU=Groups,DC=corp,DC=example" \
  -ldap-admin-group "CN=NetOps-Admins,OU=Groups,DC=corp,DC=example"

# OpenLDAP: the same with -ldap-preset openldap
```

| Opción | |
|---|---|
| `-ldap` | `ldaps://host` (puerto 636), o `ldap://host` (389), que se cifra con StartTLS |
| `-ldap-bind-dn` | una cuenta de servicio que puede leer personas y grupos; su contraseña viene de `-ldap-bind-password-file`, `-ldap-bind-password-cmd` o `TRAFFIC66_LDAP_PASSWORD` |
| `-ldap-base` | dónde se buscan las personas |
| `-ldap-group` | sus miembros pueden entrar; vacío deja entrar a cualquiera que encuentre el filtro de usuarios |
| `-ldap-admin-group` | sus miembros entran como administradores |
| `-ldap-preset` | `ad` (por defecto) u `openldap`: los filtros de abajo |
| `-ldap-user-filter`, `-ldap-group-filter`, `-ldap-name-attr` | para cambiar los filtros del preajuste |
| `-ldap-ca` | una autoridad de certificación PEM para el certificado del directorio, cuando la del sistema no lo cubre |
| `-ldap-insecure` | permite `ldap://` sin StartTLS; las contraseñas cruzan entonces la red sin cifrar |

Los ajustes guardados en la página se conservan en `ldap.json` en el directorio
de datos (legible solo por el usuario de traffic66, porque contiene la contraseña
de la cuenta de servicio) y desde entonces prevalecen sobre las opciones.
**Probar** en la página realiza un inicio de sesión paso a paso (conexión, cuenta
de servicio, buscar al usuario, contraseña, grupos) y muestra dónde se detiene,
antes de guardar nada.

Cómo transcurre un inicio de sesión: la cuenta de servicio encuentra la única
entrada que coincide con el nombre escrito (`sAMAccountName` o `userPrincipalName` en AD, `uid` en
OpenLDAP; las cuentas de AD deshabilitadas no se encuentran), traffic66 comprueba la
contraseña vinculándose como esa entrada y luego busca a la persona en los grupos.
Los grupos de AD cuentan por muy anidados que estén. Un nombre encontrado dos veces, una
contraseña vacía y una persona que no está en ninguno de los grupos se rechazan.

- Un nombre que también es una cuenta local siempre se refiere a la local; no se
  consulta el directorio. `admin` sigue siendo local y es la forma de entrar cuando
  el directorio no funciona.
- Los usuarios del directorio entran con el nombre que el directorio tiene para ellos, así que
  `Alice` y `alice@corp.example` son la misma persona.
- Quien es deshabilitado o sacado del grupo pierde su sesión en menos de
  cinco minutos. Si no se puede llegar al directorio, las sesiones siguen y a
  los nuevos inicios de sesión se les avisa.
- Los administradores del directorio pueden cambiar la instalación, pero no las cuentas
  locales ni los ajustes del directorio: esos quedan en manos del `admin` local.
- Si la licencia termina, el inicio de sesión por directorio se detiene; las cuentas locales y
  todo lo demás siguen funcionando.
- Las formas de inicio de sesión que usa un programa (tokens de API, autenticación Basic) son para cuentas
  locales.

## 4. Enviar flujos desde los equipos

`192.0.2.50` es traffic66 y `192.0.2.1` el equipo. Fije el timeout activo en
60 segundos, deje que los equipos NetFlow/IPFIX exporten sus opciones de
muestreador y muestree **cada interfaz en entrada** (o solo las interfaces
de borde): así cada paquete cuenta una sola vez. Tasas sFlow: alrededor de
1:1000 para 1 Gb/s, 1:4096 para 10 Gb/s, 1:8192 para 40/100 Gb/s.

Configuración para Cisco, Huawei, H3C, Juniper, Arista, MikroTik y softflowd: [Ejemplos → Configuración de equipos](#device-configuration).

<a id="5-check-that-flows-arrive"></a>

## 5. Comprobar que llegan los flujos

**Configuración** muestra en segundos cada equipo que envía algo: protocolo,
tasa de muestreo, pérdidas, las interfaces que muestrea y qué corregir
cuando el estado no está en verde. Las pérdidas de sFlow se dividen en
pérdidas por el camino (suba `net.core.rmem_max` si `netstat -su` muestra
errores de búfer) y muestras que descartó el propio equipo.

Justo después de arrancar es normal esperar un poco: los gráficos van un minuto por detrás, los datos NetFlow v9/IPFIX esperan la plantilla del equipo y los registros de un equipo que aún no ha enviado su tasa de muestreo se retienen hasta 5 minutos (`-sampling-wait`), luego se cuentan como 1:1 y se señalan aquí.

![Configuración: cada equipo con su protocolo, muestreo, pérdidas y qué corregir](images/sources.png)

¿Falta un equipo? Ejecute `sudo tcpdump -ni any udp port 6343 or udp port 2055
or udp port 4739`: si no aparece nada, el problema es el enrutamiento, un
firewall o la configuración del equipo; si llegan paquetes pero no hay nada
en **Configuración**, es el firewall local o `-listen`.
`traffic66 simulate -to 192.0.2.50` desde otra máquina prueba el camino con
equipos simulados.

<a id="6-interfaces-and-counters"></a>

## 6. Interfaces y contadores

Las cifras de flujo son estimaciones (muestras × tasa de muestreo).
**Verificación de interfaces** las compara con los contadores de interfaz
del equipo (contadores sFlow, o SNMP mediante una línea `snmp` en Nombres) y
explica por qué difieren: interfaces sin muestrear, el mismo tráfico
muestreado dos veces, pérdidas por el camino o una tasa de muestreo
desconocida. Cada interfaz tiene un gráfico en bits/s y otro en paquetes/s,
la entrada en verde y la salida en azul, los contadores discontinuos.

En cada fila, **✎** asigna un nombre y una etiqueta corta (como *uplink*) y
**☆** la convierte en la interfaz predeterminada (★), en la que se abren las
páginas.

Un equipo que muestrea solo algunas interfaces muestra también los otros
extremos de esos flujos. Estas **interfaces del otro extremo** aparecen al
final en letra pequeña y gris: solo contienen el tráfico que pasa por la
interfaz muestreada. La interfaz muestreada se conoce por la fuente de datos
de sFlow o por el campo flowDirection (IPFIX 61); sin él, es la interfaz que
lleva el 90% del tráfico del equipo.

![Verificación de interfaces: tráfico de cada interfaz, y la estimación de flujos junto al contador del equipo](images/interfaces.png)

traffic66 ya usa la tasa que aplicó el equipo, espera a las tasas
desconocidas, compensa las pérdidas de exportación, reparte los flujos
largos entre sus minutos y añade 18 bytes por paquete de sobrecarga
Ethernet a NetFlow/IPFIX (`-l2-overhead`).

<a id="7-names-countries-and-threat-lists"></a>

## 7. Nombres, países y listas de amenazas

Haga clic en cualquier dirección y elija **Ponerle nombre…**, o use
**Inventario**. Los nombres se guardan en `inventory.txt`
dentro del directorio de datos:

```
net    10.10.0.0/16    Office LAN                  # your networks
net    203.0.113.0/24  Public servers country=JP    # country: lines on the world map
device 192.0.2.1       Core router
device 192.0.2.9       Branch firewall unsampled    # exports every packet
iface  192.0.2.1 3     ISP uplink speed=1000000000 tag=uplink default
host   10.10.3.27      Finance PC
snmp   192.0.2.1       public                       # read counters over SNMPv2c
snmp   192.0.2.9       s3cret  10.99.0.9:161        # other management address
product Shop vip=203.0.113.10,203.0.113.11  # facturadas juntas (Enterprise, MSP)
```

Los rangos privados siempre son suyos. Los cambios se aplican con
**Guardar**, sin reiniciar.

Los países y las redes (AS) funcionan de entrada con las bases gratuitas
Lite de DB-IP ([CC BY 4.0](https://creativecommons.org/licenses/by/4.0/), "IP
Geolocation by DB-IP", [db-ip.com](https://db-ip.com)); **Configuración**
las actualiza, o acepta en su lugar archivos de MaxMind GeoLite2, IPinfo Lite
o IPtoASN. Contornos del mapa: [Natural Earth](https://www.naturalearthdata.com).

![Geografía y redes: tráfico remoto por país en un mapa del mundo](images/geo.png)

Las listas de amenazas se suben en **Configuración → Fuentes de inteligencia**: un archivo o texto pegado con una dirección, red o número de AS (`AS64500`) por línea, o una exportación CSV, de la que se toma la primera dirección de cada línea. Una lista se aplica en el acto a los flujos que llegan después y puede llevar una nota y una fecha de caducidad, tras la cual deja de coincidir. traffic66 nunca descarga una lista. Las **Direcciones de confianza** de la misma página no coinciden con ninguna lista, como sus propios escáneres o servidores DNS. Un archivo colocado en `<data>/threats/<name>.txt` también se lee al arrancar. Las coincidencias aparecen en **Inteligencia de amenazas**, con el país/región y la red (AS) del extremo remoto. **Búsqueda retroactiva** recorre con una lista los registros de flujo de los últimos 30 días, de modo que también se encuentran los contactos anteriores a la subida (Enterprise, MSP).

![Inteligencia de amenazas: un host interno enviando datos a una dirección de una lista de amenazas](images/threats.png)

<a id="8-using-the-web-ui"></a>

## 8. Uso de la interfaz web

Se puede hacer clic en cualquier valor de cualquier página: **Mostrar solo
esto** / **Excluir esto** (los filtros se aplican a todas las páginas),
**Ver sus registros de flujo**, **Ver detalles** (una página sobre un host
o servicio), **Ponerle nombre…**, **Buscarlo en línea**, **Copiar**.

| Página | Qué muestra |
|---|---|
| Resumen | Ancho de banda actual, tráfico en el rango, hosts internos y remotos activos, y cuánto coinciden los flujos con los contadores de los equipos; ancho de banda por aplicación (total, entrante o saliente) frente a ayer o la semana pasada; dirección del tráfico y protocolos; principales clientes y servicios; hallazgos; estado de la recogida |
| TOP | Las 66 primeras conversaciones, ordenables por cualquier columna, o agrupadas por aplicación, red, segmento, equipo, encapsulación, VLAN; los 33 interlocutores principales |
| Detalles del tráfico | Gráficos de anillos: servidores y sus clientes (o al revés), y servicios |
| Rutas de tráfico | Host → aplicación → país, o cliente → servicio → servidor, o por red |
| Verificación de interfaces | Cada interfaz en el tiempo frente a sus contadores; nombres, etiquetas, la predeterminada |
| Registros de flujo | Los flujos individuales, en vivo cada 5 segundos o para cualquier rango de tiempo |
| Hallazgos, Inteligencia de amenazas | Qué requiere atención ([más abajo](#findings)); tráfico con direcciones listadas |
| Geografía y redes | Un mapa del mundo por país, redes (AS) en el tiempo |
| Integraciones | Envío de hallazgos a un colector syslog ([más abajo](#sending-findings-to-a-collector)) y enlaces para otras plataformas; con las licencias Enterprise y MSP |
| Configuración | Pestañas: **Configuración** (equipos, muestreo, pérdidas, SNMP, bases de datos), **Inventario** (nombres), **Cuenta**, **Registro y compra** (número de instalación, licencia, logotipo) |
| Análisis offline de pcap, Limpieza de datos | Archivos de captura ([más abajo](#9-offline-pcap-terminal-ui-local-capture)); borrado de datos antiguos |

Encima de las páginas: **Interfaz** (todas, o una interfaz muestreada; las
páginas de tráfico muestran entonces solo el tráfico que pasa por ella), el
rango de tiempo (15 o 30 minutos, 1, 6, 12 o 24 horas, 7 o 30 días, o
personalizado; los botones muestran 15M, 30M, 1H, 6H, 12H, 1D, 1W, 30D: M
minutos, H horas, D días, W semanas), la actualización automática (cada 20
segundos a 5 minutos, según el rango) y **Copiar enlace** para la vista
exacta. El idioma y el tema de color (Claro, Negro, Turquesa, Naranja,
Medianoche; el botón pasa al siguiente) están arriba del menú, bajo el
logotipo, junto con la versión y el estado del registro. Los gráficos terminan
donde los datos están completos: con NetFlow/IPFIX, tan tarde como exporten
los equipos (como mucho 2 minutos). Los rangos de más de 6 horas empiezan en
una hora en punto; una interfaz durante 7 o 30 días lee el detalle de flujos,
así que es más lento y llega solo hasta donde se conserva el detalle.

![TOP: las 66 primeras conversaciones, ordenables por cualquier columna](images/topn.png)

![Detalles del tráfico: servidores con sus clientes, y servicios con sus servidores, en gráficos de anillos](images/traffic.png)

![Detalles de un host: los hallazgos sobre él, su tráfico, con quién habla, servicios, países y últimos flujos](images/detail.png)

![Rutas de tráfico: qué host usa qué aplicación hacia qué país](images/paths.png)

![Resumen en chino](images/overview-zh.png)

<a id="findings"></a>

### Hallazgos

Se comprueban cada 5 minutos sobre los últimos 10; algo que dura una hora es
un único hallazgo que va creciendo.

| Hallazgo | Qué significa |
|---|---|
| Escaneo, escaneo de puertos | Pequeñas sondas a muchos hosts en un puerto, o a muchos puertos de un host |
| Adivinación de contraseñas | Muchas conexiones cortas a un servicio de inicio de sesión |
| Movimiento lateral | Compartición de archivos o administración remota hacia hosts internos que nunca antes la ofrecieron |
| Subida inusual | 100 MB en 10 minutos a una dirección nueva, el triple de lo que volvió |
| Inundación | 20.000+ paquetes pequeños/s hacia una dirección, diez veces su ritmo habitual |
| Lista de amenazas | Tráfico con una dirección listada |
| Política de países/regiones | Tráfico con un país/región definido en **Configuración → Fuentes de inteligencia**; una conexión desde allí cuenta cuando el host interno la responde (Enterprise, MSP) |

Desde dentro de su red son de gravedad alta, desde internet baja.
**Resuelto** cierra un hallazgo, **No es un problema** lo silencia para
siempre. El movimiento lateral y las subidas necesitan un día de historial.
A través de un muestreo 1:4096 el ataque de la demo se detecta por completo;
los escaneos muy pequeños pueden ocultarse tras el muestreo.

**Límites de tráfico (Enterprise, MSP).** Añada líneas `watch` al inventario para que se le avise cuando una línea de producto o una dirección salga de sus límites: `watch Shop min=20M drop=50% for=10m`, `watch 203.0.113.10 dir=in max=2G`. El nombre es una línea de producto o una dirección; `max` y `min` son bits por segundo (con k, M o G); `surge` y `drop` son porcentajes por encima o por debajo del mismo momento de hace una semana; `dir` es `in`, `out` o `total` (por defecto); `for` es cuántos minutos debe mantenerse el límite, de 5 a 60 (10 por defecto). Cada límite roto es un hallazgo (alto para un mínimo o una caída, medio para un máximo o un pico), enviado al colector como los demás, y al recuperarse sigue un hallazgo «de nuevo dentro de los límites». No se dice nada mientras no llegue ningún flujo. Un pico o una caída se juzga frente a la mediana de la misma hora en las últimas cuatro semanas (hace falta al menos una semana anterior y una referencia de al menos 100 kbit/s). Un hallazgo indica con quién fue el tráfico (las direcciones y puertos que más cambiaron), sigue siendo uno solo mientras el límite esté roto y solo se cierra cuando el tráfico lleva un margen del 10 % dentro; el hallazgo «de nuevo dentro de los límites» indica cuánto duró y el pico. La pestaña «Límites de tráfico» de la página Integraciones muestra el estado de cada regla, sugiere límites a partir de los últimos 30 días y prueba un límite con los últimos 7 días (Probar) antes de añadirlo.

**Alertas por correo y webhook (Enterprise, MSP).** La pestaña Alertas de tráfico de la página Integraciones vigila por sí sola las direcciones individuales con más tráfico y envía un correo y un webhook cuando una de ellas sube o cae bruscamente, y nada más. Las direcciones vigiladas son las VIP de producto (las direcciones `vip=` de las líneas `product`) cuya hora de más tráfico en los últimos 7 días llegó aproximadamente al umbral (3 Gbit/s por defecto); se eligen de nuevo una vez al día, las de más tráfico primero, 200 como máximo. Cada una se juzga como una regla de subida o de caída: frente a la mediana de la misma hora en las últimas cuatro semanas, de modo que una dirección con mucho tráfico de día y poco de noche solo se juzga en las horas en que suele estar por encima del umbral. Por defecto, una subida del 100 %, una caída del 50 %, mantenidas 10 minutos; los cuatro valores se pueden cambiar. Se envían como máximo 30 mensajes por hora (modificable); las alertas que lo superan se cuentan y se resumen en un mensaje cuando la hora lo permite. No se envía mensaje al recuperarse. No se informa de una caída mientras un equipo que suele exportar a esa hora (al menos el 1 % del tráfico en las mismas horas una semana antes) no envía ningún registro, para que un exportador parado no parezca una caída de tráfico. Una dirección con su propia línea `watch` se deja a esa línea. El correo sale por su servidor SMTP (TLS, STARTTLS o ninguno, con o sin inicio de sesión); el webhook envía JSON, o el mensaje de texto de WeCom, DingTalk, Feishu o Slack (DingTalk con firma no está soportado; use su ajuste de seguridad por palabra clave o por IP). **Probar** envía un mensaje por ambas vías. Los ajustes se guardan en `notify.json` en el directorio de datos, legible solo por el usuario del servicio, ya que contiene la contraseña SMTP. Leídos con un token de API, los ajustes muestran solo el host del webhook, y un error al enviarle nombra solo el host, porque la dirección de un webhook de chat lleva su clave. La dirección de metadatos de una máquina en la nube (169.254.169.254 y el resto de 169.254.0.0/16, fd00:ec2::254, 100.100.100.200) se rechaza como servidor de correo o webhook, también cuando un nombre lleva allí, y en un webhook que responde con una redirección esa respuesta se toma como resultado: la redirección no se sigue. Los mensajes están en inglés.

**Informe programado por correo (Enterprise, MSP).** La pestaña Informe programado de la página Integraciones envía por correo la página de informes del día, la semana (lunes a domingo) o el mes anterior a una hora elegida del reloj del servidor, a través del servidor de correo configurado en la pestaña Alertas de tráfico, a sus propios destinatarios o, si no se indica ninguno, a los de las alertas. El correo es texto simple: el total, la media, el pico y el percentil 95 del tráfico, los flujos y los hosts internos, el percentil 95 de las 20 interfaces con más tráfico, los principales hosts, aplicaciones y países/regiones, y el número de hallazgos por gravedad. El primer informe tras activarlo es el del siguiente periodo completo. Un informe que no se pudo enviar se reintenta media hora después, y uno que venció mientras traffic66 estaba detenido se envía al volver a arrancar, solo el del último periodo. **Enviar el último ahora** envía al momento el último periodo completo. Los ajustes se guardan en `report-mail.json` en el directorio de datos.

![Hallazgos: cada paso de un ataque, encontrado a través de un muestreo sFlow 1:4096](images/findings.png)

<a id="9-offline-pcap-terminal-ui-local-capture"></a>

### Estadísticas de tráfico y cuentas de solo lectura

**Facturación** muestra todos los objetos de facturación lado a lado: tarjetas de resumen (total, entrada, salida, tráfico interno, número de objetos, período anterior), una tendencia y una tabla agrupada por línea de producto, IP, subred o todos los objetos, con cuota, período anterior, cambio y percentil 95 por fila. La ventana es hoy, 7 o 30 días, este mes, el mes pasado o un rango libre; la granularidad es diaria o mensual. Las filas se pueden buscar, ordenar y abren su detalle diario, el reparto de miembros y los estados congelados. Una línea de producto son VIP facturadas juntas: en el inventario, `product <nombre> vip=203.0.113.10,203.0.113.11` (una dirección pertenece a una sola línea). Las filas se agrupan por línea de producto, grupo de IP (una línea `net` del inventario), IP única, subred o todos los objetos, cincuenta por página. El cuadro de búsqueda abre una factura directamente: una IP única, varias IP facturadas juntas o un rango CIDR; una escritura casi correcta se rechaza con la más cercana que funciona. Un miembro de un grupo lleva a esa IP única, con migas de pan para volver.

**Exportar** escribe las mismas cifras en un archivo: CSV o JSON, toda la agrupación o un archivo por grupo en un zip, con un nombre de archivo elegido: `{object}`, `{group}`, `{month}`, `{date}`, `{from}` y `{to}` se rellenan, y un nombre inutilizable se rechaza con una sugerencia. El archivo lleva su base de conteo (entrada + salida, tráfico interno contado una vez, registros de flujo muestreados, ventana y completitud), para seguir diciendo qué significan sus cifras fuera de la página. Un mes terminado también se congela por línea de producto como **estado mensual** (cifras por hora, SHA-256, nunca reescrito), listado bajo la tabla para descargar, imprimir y comprobar. La facturación viene con las licencias Enterprise y MSP; también se puede facturar una subred entera.

**Precios.** Una línea de productos puede llevar su precio en su línea de inventario, y la página de Facturación muestra entonces importes junto a los volúmenes: devengado en el período, previsión a fin de período y factura del período anterior. `product Public web vip=203.0.113.5 billing=95 commit=300Mbps price=3000/Mbps` factura el percentil 95 de las muestras de cinco minutos —el 5 % más alto del mes apartado, cada muestra leyendo el mayor de entrante y saliente (`dir=max`, por defecto; también `dir=in`, `dir=out`, `dir=sum`)—, con el compromiso como suelo siempre facturado. `product Shop vip=203.0.113.10 billing=volume included=1TB price=10/GB` factura el volumen total (`dir` es entrante+saliente por defecto), el volumen incluido gratis y el resto por GB. `tiers=10TB:10,50TB:8,*:6` (volumen) o `tiers=100Mbps:3000,*:2000` (95) tarifa el exceso por tramos en vez de un precio único. `pool All services members=Shop,Public_web billing=95 commit=500Mbps price=2500/Mbps` factura varias líneas de productos y direcciones sueltas como una: las muestras se fusionan primero y luego se toma el valor, y el compromiso o el volumen incluido se comparte; un nombre de miembro escribe un espacio como `_`, y las líneas miembro no muestran importe propio, nada se factura dos veces. `currency ¥` (o `currency $ 2`) dice cómo se escriben los importes; el yen sin decimales es el defecto. Las muestras de cinco minutos se guardan solo para objetos con precio, 13 meses; una línea sin campos de facturación muestra volúmenes y su percentil 95, y no se adivina ningún importe.

**Facturación de clientes.** La página Facturación de clientes (en la navegación, con las licencias Enterprise y MSP) factura a los clientes por contrato. Un cliente tiene una moneda, un tipo de impuesto y una zona horaria; un contrato nombra los productos que factura, su inicio y su fin, el día en que empieza un ciclo y sus líneas: una medida (percentil 95, pico, promedio o volumen total), una dirección, una unidad, un mínimo, tramos de precio, cuotas fijas y descuentos. Un ciclo puede previsualizarse mientras transcurre. Una vez terminado se congela: la factura, con las mediciones que la respaldan, se escribe una sola vez con un SHA-256 y nunca cambia; una corrección es una versión nueva, una retirada una anulación, ambas con un motivo. Una factura que se apoya en mediciones incompletas solo se congela si se pide, con un motivo que se queda con ella. El registro de auditoría encadena cada cambio, y la página comprueba la cadena y cada archivo. Las facturas se exportan como CSV o JSON y se imprimen como una página A4. Todo se guarda en la carpeta `billing` del directorio de datos y entra en una copia de seguridad.

**Coste de tránsito.** Los administradores ven en la misma página una segunda fila de pestañas para lo que cuesta el ancho de banda: **Proveedores**, **Enlaces**, **Contratos de coste**, **Extractos**, **Margen** y un registro de **Auditoría** propio. Un enlace es una interfaz de un dispositivo: el puerto de un proveedor de tránsito, un puerto de un punto de intercambio. Un contrato de proveedor nombra enlaces donde un contrato de cliente nombra productos, y se tarifica con las mismas reglas (medida, sentido, mínimo, tramos, cuotas, descuentos) a partir de las tasas medidas del enlace; sus ciclos se previsualizan, se congelan, se corrigen y se anulan como las facturas, y uno congelado muestra un gráfico de las tasas medidas con la marca del percentil. Para ello, los contadores de interfaz se conservan 13 meses como tasas de 5 minutos; un intervalo de 5 minutos que los contadores cubrieron menos de la mitad (el sondeo se detuvo, un contador se reinició) no se usa como medida. **Facturas del proveedor:** la factura que el proveedor envió para un ciclo puede registrarse junto a la calculada aquí, y la diferencia se muestra en importe y en porcentaje (verde por debajo del 1 %, ámbar por debajo del 5 %). **Margen** toma un día y, para cada ciclo de contrato que lo contiene, enfrenta los ingresos de los clientes con el coste de los proveedores; el coste se reparte entre los clientes según el tráfico que llevó cada uno, y el coste que no llevó el tráfico de ningún cliente aparece como no asignado. Los importes se suman en la moneda del primer proveedor; un importe en otra moneda se lista aparte, sin convertir. Todo se guarda en la carpeta `cost` del directorio de datos y entra en la copia de seguridad; como la facturación de clientes, requiere la licencia Enterprise o MSP.

En **Integraciones**, el administrador puede dar a un área de negocio una cuenta de solo lectura ligada a una VIP o línea de producto. Inicia sesión como cualquier cuenta, pero solo ve las estadísticas de tráfico de ese objeto: una ventana de 14 días como máximo, 60 consultas por minuto como máximo, ninguna otra página y ningún cambio. No puede cambiar su propia contraseña; la restablece el administrador. Puede exportar sus propias cifras y descargar los estados congelados de su línea; el servidor limita cada respuesta al objeto vinculado, sea cual sea la agrupación pedida.

## 9. Análisis offline de pcap, interfaz de terminal, captura local

**Análisis offline de pcap** muestra capturas de paquetes (pcap, pcapng) con
las mismas páginas, aparte de los datos en vivo: `traffic66 a.pcap b.pcapng`
arranca en 127.0.0.1 y abre el navegador (hasta 3 archivos, 3 GB; Ctrl+C
borra los datos importados), o suba en esa página hasta 3 archivos de 50 MB.
Se analiza un archivo a la vez, cada uno en su propia base de datos:
**Analizar** en la fila de un archivo lo muestra en todas las páginas, y la
barra superior cambia a otro. Trabaja con flujos, no con el contenido de los
paquetes. Los fragmentos IP no se reensamblan: los fragmentos tras el primero no llevan puertos y aparecen como un flujo propio. El intervalo de tiempo sale de las marcas de tiempo de los propios paquetes; las llamadas a la API pasan `from` y `to` que lo cubran.

![Análisis offline: archivos de captura con sus paquetes, flujos y tiempo](images/sandbox.png)

**Interfaz de terminal**: `traffic66 tui` en la máquina de traffic66, o
`TRAFFIC66_PASSWORD=… traffic66 tui -server http://192.0.2.50:8066 -user admin`.
Tres páginas: **1 Top** (clientes, servidores, aplicaciones, puertos, redes (AS) y países/regiones por tasa; ← → cambia, Enter abre acciones), **2 Interfaces** (tasa, uso y conciliación por equipo e interfaz, con el muestreo y la pérdida de cada equipo; Enter despliega la tendencia y los hosts/aplicaciones principales) y **3 Buscar** (registros de flujo para filtros como `ip:10.0.0.5 net:10.0.0.0/8 asn:13335 port:443 cc:US dev:192.0.2.1`). Teclas: `/` filtro, Retroceso/`c` quitar/borrar, `t` periodo (5 min a 24 horas), `u` bits/s, bytes o paquetes/s, `p` pausa, `+`/`-` intervalo de actualización, `w` abre la misma vista en el navegador, `?` ayuda, `q` salir; `-lang` elige el idioma y `NO_COLOR` quita los colores.

![Interfaz de terminal: Top](images/tui-top.png)

![Interfaz de terminal: interfaces](images/tui-interfaces.png)

**Captura local** construye flujos desde una interfaz local, idealmente un
puerto conectado al puerto espejo de un switch: `traffic66 interfaces` las
lista y `-capture eth1` captura. En Windows:

```
traffic66.exe interfaces          # list the network cards: name, number, address
traffic66.exe -capture Wi-Fi      # capture on the wireless card (or by number: -capture 2)
```

Linux necesita root o `setcap cap_net_raw,cap_net_admin+ep`, macOS root,
Windows [Npcap](https://npcap.com). Los flujos capturados provienen del
equipo `127.0.0.1`. La captura local no tiene interfaces ni contadores del
equipo, así que **Verificación de interfaces** no tiene nada que comparar
para ella.

<a id="sending-findings-to-a-collector"></a>

### Enviar hallazgos a un colector

Una instalación con licencia Enterprise o MSP puede enviar cada hallazgo a un colector syslog en cuanto se ve por primera vez:

```
traffic66 serve -syslog siem.example.com:514 -syslog-format cef
```

`-syslog-transport` es `udp`, `tcp` o `tls`; `-syslog-min-sev` es la gravedad mínima que vale la pena enviar; `-syslog-url https://traffic66.example.com` pone en cada mensaje un enlace al hallazgo. `-syslog-ascii` escapa todo lo que no es ASCII, para colectores que estropean UTF-8.

El formato se elige, porque lo que se analiza por sí solo depende de lo que ya usa:

| `-syslog-format` | lo leen sin escribir un analizador |
|---|---|
| `cef` (por defecto) | ArcSight, QRadar, Splunk, Graylog, Elastic, Wazuh |
| `leef` | QRadar, de forma nativa |
| `json` | Elastic y Splunk — los nombres son Elastic Common Schema |
| `text` | una persona |

El sobre es RFC 5424 en todo caso, y lleva el id del hallazgo, su tipo y la tasa de muestreo aunque el cuerpo sea texto plano.

Tres cosas hacen que valga la pena contar estos mensajes y no solo leerlos. El tipo de evento (`scan`, `brute`, `exfil` …) es una palabra fija que nunca cambia con la redacción ni la traducción, así que un panel agrupado por él no se rompe cuando se mejora una frase. Un hallazgo es **un** evento con un id, enviado cuando se ve por primera vez y no en cada pasada de detección, así que una noche de adivinar contraseñas es un incidente y no cuarenta. Y la tasa de muestreo viaja en cada mensaje: traffic66 detecta sobre datos muestreados, así que los bytes y paquetes son estimaciones, y un colector que los suma sin saberlo produce una cifra que nadie puede defender.

<a id="10-options-and-data"></a>

## 10. Opciones y datos

`traffic66 -h` lo lista todo. Las más usadas:

| Opción | Por defecto | |
|---|---|---|
| `-data` | `traffic66-data` junto al programa | directorio de datos |
| `-addr` | `:8066` | interfaz web; `127.0.0.1:8066` solo para esta máquina |
| `-listen` | `sflow=:6343,netflow=:2055,ipfix=:4739` | colectores UDP; vacío los desactiva |
| `-retention-days` | `7` | días de detalle de flujos; los resúmenes se guardan 180 días |
| `-min-free` | `auto` | espacio libre que se mantiene en el disco de datos; por debajo se eliminan antes los archivos de flujo más antiguos (los resúmenes se conservan); `0` lo desactiva |
| `-memory` | `0.10` | fracción de la RAM para la caché de la base de datos |
| `-sampling-wait` | `5m` | cuánto esperan los registros a una tasa de muestreo |
| `-capture` | | interfaz local (repetible) |
| `-no-dns` | | sin resoluciones inversas |

El directorio de datos contiene `raw/` (detalle, un archivo por hora),
`traffic66.duckdb` (resúmenes y contadores), `password`, `inventory.txt`,
`license.json`, su logotipo y las bases de datos. Para la copia de seguridad use `traffic66 backup` y para restaurarla
`traffic66 restore` (véase §12); para actualizar, reemplace el archivo del programa. **Limpieza de datos** borra los datos de más de 7–120
días, o todos.
La limpieza solo elimina los datos de flujo: las cifras de facturación y las
muestras del coste de tránsito se conservan.

<a id="device-locations"></a>

### Ubicación de los equipos

Una pestaña de la página de inventario. Una imagen de dónde vienen los flujos: para cada equipo que envía flujos, la sala y el rack donde está, y para cada uno de sus puertos el operador y el ID de circuito al que sale. Los equipos y puertos aparecen solos a partir de los flujos; pulse Editar para escribir la sala y el rack del equipo y el operador y circuito de cada puerto en un solo formulario. Se rellena una vez y se guarda en `inventory.txt` junto a los nombres (`device 192.0.2.1 Core router room=Room_1 rack=A03`, `iface 192.0.2.1 3 Uplink isp=China_Telecom circuit=SH-12345`; un espacio se escribe `_`). No se consulta nada con ello. Todos los que inician sesión lo ven; el administrador lo edita.

<a id="licence"></a>

### Licencia

Código fuente disponible bajo dos licencias estándar ([LICENSING.md](../LICENSING.md)): la [PolyForm Noncommercial License 1.0.0](../LICENSE.md) para uso no comercial (personal, centros educativos, organizaciones benéficas, investigación, administración pública) y la [PolyForm Free Trial License 1.0.0](../LICENSE-FREE-TRIAL.md) para la evaluación por una empresa durante menos de 32 días. Cualquier otro uso, incluido el uso en producción por una empresa, requiere una licencia comercial. Nunca se desactiva nada. El pie de cada página muestra el número de instalación; envíelo al autor y ponga el `license.json` que reciba en el directorio de datos. Contacto: <route66traffic66@gmail.com>.

Un administrador también puede instalarla desde la página: **Configuración →
Registro y compra**, pega el contenido de `license.json` o elige el archivo y
pulsa **Instalar**. Se comprueba antes de escribir nada; si se rechaza, se
indica el motivo.

<a id="11-security-troubleshooting"></a>

**Ediciones.** Standard quita la marca de evaluación y hace legal el uso en producción; además permite 10 cuentas. Enterprise añade las páginas Hallazgos, Estadísticas de tráfico, Comprobación de interfaces e Inventario, además de cuentas de solo lectura, gráficos incrustados, un logotipo propio, salida syslog e inicio de sesión con LDAP / AD. MSP añade la marca blanca. Cuentas web locales: 3 sin registrar, 10 con Standard y sin límite con Enterprise y MSP; las cuentas de solo lectura y los inicios de sesión LDAP / AD no cuentan.

**Marca blanca.** Con una licencia que la incluye (MSP, o añadida a otra), un administrador puede poner el nombre de producto y la dirección de ayuda del cliente en **Registro y compra → Marca blanca**. Todos salvo los administradores ven entonces ese nombre en lugar de traffic66 —en las páginas, el título del navegador, los gráficos incrustados y los nombres de los archivos exportados— y dejan de ver la versión, la licencia y este manual. El programa, sus opciones, archivos, registro y nombres de métricas conservan los suyos.

## 11. Seguridad y solución de problemas

Detrás de un proxy inverso, vea [Proxy inverso](#reverse-proxy).

Una instalación nueva sirve la interfaz web por HTTPS con un certificado
autofirmado que crea ella misma. Una instalación que ya existe conserva su
esquema al actualizarse. En cualquier caso, cualquier instalación, registrada
o no, puede servir HTTPS por sí misma:

```
traffic66 serve -tls                                  # a certificate kept in the data directory
traffic66 serve -tls-cert fullchain.pem -tls-key key.pem   # your own
```

`-tls` crea un certificado para cada nombre al que responde esta máquina, lo
guarda en el directorio de datos para que no cambie entre reinicios, lo
sustituye un mes antes de que caduque e imprime su huella SHA-256 al arrancar.
Nadie confía en un certificado así, de modo que el navegador avisa una vez:
compruebe la huella, o descargue `https://<host>:8066/tls.crt` y añádalo a sus
certificados de confianza. La clave se escribe legible solo por su propietario
donde eso tiene sentido; en Windows es tan privada como el directorio de datos,
que es también lo que protege el archivo de contraseñas que hay al lado. Un
proxy delante funciona igual, si prefiere guardar allí el certificado: deje la
interfaz web en esta máquina (`-addr 127.0.0.1:8066`) detrás de `caddy reverse-proxy
--from traffic66.example.com --to 127.0.0.1:8066`, o acceda por un túnel SSH. Lo
que conviene evitar es HTTP simple en todas las interfaces, que envía la
contraseña y la cookie de sesión por la red en claro. Permita los puertos UDP
solo desde sus equipos. Las comunidades SNMP se guardan en texto claro; use
comunidades de solo lectura.

HTTPS también se puede activar en la página: **Ajustes → Certificado SSL**. Un certificado autofirmado (creado aquí, válido un año, renovado por sí solo) y un certificado subido son gratuitos en toda instalación; los certificados automáticos de Let's Encrypt son una función de registro. El mismo puerto responde entonces a HTTP y HTTPS, y HTTP puede redirigirse a HTTPS. Los certificados automáticos necesitan que este servidor sea alcanzable desde internet: el dominio debe apuntar a él y los puertos 80 y 443 deben llegar a él (rediríjalos si está tras NAT); sin eso la autoridad no puede comprobar el dominio, así que use un certificado autofirmado o subido. Apagar HTTPS en la página elimina el certificado y la clave guardados. Si se dan las opciones `-tls`, mandan ellas y la página solo muestra el certificado en uso. Una instalación nueva arranca con HTTPS y un certificado autofirmado; cambie a HTTP en texto plano en Ajustes → Certificado SSL, o inicie con `-http` para forzar texto plano en esa ejecución. Una instalación existente conserva su modo actual al actualizar.

| Síntoma | Solución |
|---|---|
| "esperando la tasa de muestreo" | Exporte las opciones del muestreador, o `unsampled` en la línea del equipo |
| Por debajo de los contadores | Interfaces sin muestrear, pérdidas o un timeout activo de más de 60 s |
| Por encima de los contadores | El mismo tráfico muestreado en dos interfaces o equipos |
| Olvidó la contraseña | `traffic66 passwd` en la máquina de traffic66 |
| `Conflicting lock is held` | Otro traffic66 usa este directorio de datos |
| `address already in use` | Elija otros puertos con `-addr` o `-listen` |
| Windows: "Windows protegió su PC" | **Más información** → **Ejecutar de todas formas** |

Compilar desde el código fuente: Go 1.26 y un compilador de C, luego `CGO_ENABLED=1 go build ./cmd/traffic66`.

<a id="12-install-upgrade-reverse-proxy-monitoring"></a>

## 12. Instalación, actualización, proxy inverso, monitorización

Cómo comprobar una descarga, actualizar sin perder datos, poner traffic66 detrás de nginx, Caddy o Traefik y vigilarlo con Prometheus.

<a id="verify-a-download"></a>

### Comprobar una descarga

Cada versión trae un archivo `SHA256SUMS`, una lista del software incluido (`traffic66-sbom.cdx.json`, CycloneDX) y una atestación de procedencia de GitHub Actions, que demuestra que el archivo se compiló a partir del código de este repositorio. En la carpeta de las descargas:

```
sha256sum -c SHA256SUMS --ignore-missing          # Linux
shasum -a 256 -c SHA256SUMS --ignore-missing      # macOS
gh attestation verify traffic66-linux-amd64.tar.gz -R githubflyideas/traffic66
```

Windows (PowerShell): `Get-FileHash traffic66-windows-amd64.zip` muestra el hash; debe coincidir con la línea de ese archivo en `SHA256SUMS`. `gh attestation verify` necesita GitHub CLI y es opcional.

<a id="upgrade-and-roll-back"></a>

### Actualizar y volver atrás

Detenga traffic66, haga una copia de seguridad del directorio de datos, sustituya el archivo del programa y arránquelo de nuevo. Como servicio de Linux:

```
systemctl stop traffic66
/opt/traffic66/traffic66 backup -data /opt/traffic66/traffic66-data -out /opt/traffic66/backup-before-upgrade.tar.gz
tar xzf traffic66-linux-amd64.tar.gz && cp traffic66-linux-amd64/traffic66 /opt/traffic66/
systemctl start traffic66
```

**Copia de seguridad.** Con traffic66 detenido, `traffic66 backup` escribe el directorio de datos como un único `.tar.gz` con un SHA-256 por archivo, y lo vuelve a leer antes de conservarlo. `-no-raw` deja fuera el detalle de flujos, que es la mayor parte del tamaño; los resúmenes, y con ellos los totales pasados y las cifras de facturación, quedan en la base de datos. `traffic66 restore -check FILE` comprueba una instantánea en cualquier momento. `traffic66 restore FILE` la restaura en el directorio de datos por defecto cuando está vacío (añada `-data DIR` solo para un directorio propio); con `-force`, un directorio que contiene algo se aparta, nunca se borra. Guarde las instantáneas en otro disco u otra máquina.

**Copia de seguridad a S3 en funcionamiento.** Con `-s3-bucket`, traffic66 se respalda en Amazon S3, o en un almacenamiento compatible con S3 con `-s3-endpoint` (la mayoría de los autoalojados también quieren `-s3-path-style`), sin detenerse: la base de datos se copia tal como estaba en un momento mientras la recogida continúa, y la copia se envía con los archivos pequeños (usuarios, licencia, facturación, certificados) como un único `.tar.gz`. Cada archivo de flujos se envía una vez; una copia posterior nombra los archivos que el almacenamiento ya tiene en lugar de enviarlos otra vez, de modo que, tras la primera, una copia envía la base de datos y las horas cerradas desde entonces. La copia de la base de datos necesita aproximadamente su tamaño libre en el disco de datos mientras dura la copia, además de lo que mantiene libre la protección del disco (`-min-free`); sin ese espacio la copia no empieza. Las copias se cuentan desde la más reciente del bucket, así que un reinicio no retrasa ninguna; un arranque por sí solo no hace ninguna, así que una atrasada espera un `-s3-every` entero desde el arranque, y una que falló se reintenta media hora después. Cada instalación necesita una carpeta propia (`-s3-prefix`): se rechaza una copia en una carpeta cuya última copia es de otra instalación. Las credenciales vienen de `AWS_ACCESS_KEY_ID` y `AWS_SECRET_ACCESS_KEY` (y `AWS_SESSION_TOKEN` para las temporales). Por defecto se hace una copia al día y se conservan las 30 más recientes: `-s3-every` cambia el intervalo (`0` no hace ninguna) y `-s3-keep N` conserva las N más recientes (`0` todas); las anteriores se borran, y con ellas todo objeto que ninguna copia conservada necesite. Los archivos de flujos del directorio de archivo solo se envían con `-s3-archive`; al restaurar quedan en la carpeta `archive` del directorio de datos, donde traffic66 los encuentra. Una copia contiene lo que contiene el directorio de datos, sin cifrar: entre otras cosas los hashes de contraseñas, la licencia, la contraseña SMTP y el webhook de las alertas, y la clave privada del certificado HTTPS; use un bucket que solo esta instalación pueda leer, con cifrado en reposo, y un endpoint `https://` (con un endpoint `http://` simple en otra máquina, el arranque y `traffic66 restore` avisan de que las copias cruzan la red sin cifrar). `-s3-sse AES256` hace que el almacenamiento cifre cada copia con claves que gestiona él, `-s3-sse aws:kms` con una clave KMS (`-s3-sse-kms-key`, o la predeterminada de la cuenta); sin esta opción se aplica la predeterminada del bucket, que en Amazon S3 es AES256. Un almacenamiento autoalojado las rechaza si no tiene cifrado configurado. Con `TRAFFIC66_S3_PASSPHRASE`, traffic66 cifra cada copia en esta máquina antes de enviarla (AES-256-GCM, con una clave derivada de la frase de contraseña), así que el almacenamiento no guarda nada legible; solo la lista de archivos de una copia sigue legible. En cuanto una carpeta tiene copias cifradas, se rechaza una copia sin la frase o con otra, y `traffic66 restore` necesita la misma variable. Guarde la frase fuera de esta máquina: sin ella las copias no se pueden restaurar. Al activar el cifrado se envía otra vez cada archivo de flujos, cifrado. `traffic66 restore -s3-bucket BUCKET -s3-list` lista las copias; `traffic66 restore -s3-bucket BUCKET` restaura la más reciente (`-s3-backup NAME` otra) en un directorio de datos vacío, comprobando cada archivo con su SHA-256 antes de poner nada en su sitio.

Para volver atrás, detenga traffic66, reponga el programa anterior y restaure la copia. Una versión nunca adivina datos escritos en un formato más nuevo: se detiene con un mensaje que nombra la versión que los escribió. Arránquela con otro directorio `-data`, o vuelva a la versión más nueva. Cada arranque registra cuándo escribió los datos por última vez otra versión.

Tras un corte de luz o un `kill -9`, el siguiente arranque reconstruye los resúmenes de las últimas horas a partir del detalle de flujos, de modo que las vistas de 24 horas o más no pierden nada, y lo registra.

<a id="reverse-proxy"></a>

### Proxy inverso

traffic66 rechaza inicios de sesión y cambios desde una página cuya dirección no coincide con la que ve traffic66, para que otro sitio web no pueda actuar en su nombre. Detrás de un proxy inverso, deje que el proxy pase el nombre de host del navegador (la cabecera `Host`, `X-Forwarded-Host` o `Forwarded`), o indique a traffic66 su dirección pública:

```
traffic66 serve -addr 127.0.0.1:8066 -public-url https://traffic66.example.com
```

El puerto por defecto (`:443` para https, `:80` para http) puede escribirse u omitirse. traffic66 debe estar en la raíz de su nombre de host, no bajo una ruta como `/traffic66/`. Cuando se rechaza una petición por este motivo, la página de inicio de sesión y las demás páginas lo dicen, en lugar de «contraseña incorrecta». Deje la interfaz web en esta máquina (`-addr 127.0.0.1:8066`) para que solo se llegue a ella a través del proxy.

Los inicios de sesión fallidos se cuentan por cuenta y por dirección del cliente: cinco fallos en un minuto bloquean esa cuenta desde esa dirección durante un minuto, y ninguna otra cuenta. En conexión directa, la dirección del cliente es la dirección de la que viene la conexión. Detrás de un proxy, todas las conexiones vienen del propio proxy, así que nombre el proxy con `-trusted-proxies` y haga que pase `X-Forwarded-For`. traffic66 lee esa cabecera desde el final, donde cada proxy añade la dirección desde la que le llegaron: la última dirección que no es uno de los proxies nombrados es el cliente, de modo que no se cree una dirección que el propio cliente escribió en la cabecera:

```
traffic66 serve -addr 127.0.0.1:8066 -public-url https://traffic66.example.com -trusted-proxies 127.0.0.1
```

Funcionan tanto direcciones sueltas como rangos CIDR, separados por comas (`-trusted-proxies 127.0.0.1,10.0.0.0/8`). Sin esta opción, traffic66 no puede distinguir a los usuarios detrás del proxy: los inicios de sesión fallidos contra una cuenta desde cualquier punto detrás del proxy se suman bajo la dirección del proxy, y el límite de peticiones de una cuenta de solo lectura lo comparten todos los que están detrás. Nombre solo proxies que usted controle: la cabecera de un par de confianza se cree sin comprobarla, así que un par que no sea realmente su proxy podría nombrar cualquier dirección de cliente. De cualquier otro par la cabecera se ignora, por eso está desactivado por defecto.

El esquema se pasa del mismo modo. Un proxy que termina HTTPS y reenvía en HTTP simple lo indica con `X-Forwarded-Proto: https`; traffic66 marca entonces la cookie de sesión como Secure, envía HSTS cuando su certificado es de confianza y deja pasar la petición cuando HTTPS estricto está activado (Ajustes → Certificado SSL). Esa cabecera se cree de un proxy en la misma máquina (una dirección de loopback como `127.0.0.1`) y de los nombrados en `-trusted-proxies`, y de ningún otro par. `X-Forwarded-Host` y `Forwarded` solo se creen de esos mismos proxies, y en una cabecera que lista varios valores cuenta el último: es el que añadió el proxy que está delante de traffic66. Un proxy en otra máquina se nombra, por tanto, ahí.

**nginx** (el valor por defecto `proxy_set_header Host $proxy_host;` envía la dirección interna, así que establézcalo):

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
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    }
}
```

**Caddy** pasa el nombre de host por sí solo y obtiene un certificado para él:

```
traffic66.example.com {
    reverse_proxy 127.0.0.1:8066
}
```

**Traefik** pasa el nombre de host por sí solo (`passHostHeader` está activado por defecto); configuración dinámica para el proveedor file:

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

### Monitorización

`/metrics` ofrece el estado del propio traffic66 en formato Prometheus: registros recibidos, rechazados y descartados, datagramas por puerto de recepción, errores de escritura y uso de disco. Como el resto de la interfaz web, requiere iniciar sesión; dé a Prometheus un usuario propio (`traffic66 passwd -user prometheus`) y su contraseña:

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

### Ayuda de la línea de comandos

`traffic66 help` lista las órdenes; `traffic66 help <command>` o `traffic66 <command> -h` muestra las opciones de una orden con ejemplos.

```
traffic66 help
traffic66 help serve
traffic66 help pcap
```
