[English](../README.md) | [中文](README.zh.md) | [हिन्दी](README.hi.md) | **Español** | [العربية](README.ar.md) | [Français](README.fr.md) | [বাংলা](README.bn.md) | [Português](README.pt.md) | [Bahasa Indonesia](README.id.md) | [اردو](README.ur.md) | [Русский](README.ru.md) | [Deutsch](README.de.md) | [日本語](README.ja.md) | [Tiếng Việt](README.vi.md) | [한국어](README.ko.md) | [繁體中文](README.zh-tw.md)

# traffic66 — colector y analizador de tráfico NetFlow, sFlow e IPFIX

**▶ [Demo en línea (solo lectura, datos de ejemplo)](https://githubflyideas.github.io/traffic66/demo/)**

Análisis de flujos sFlow, NetFlow e IPFIX en un solo programa: quién consume
el ancho de banda, adónde va el tráfico y si las cifras cuadran con los
contadores de interfaz de los propios equipos, en una interfaz web y en una
interfaz de terminal.

Sus datos de tráfico se quedan en su propio servidor: sin telemetría, nada se sube a ninguna parte.

Un solo programa, nada más que instalar: sin servidor de base de datos, sin Docker. Funciona en una máquina pequeña. Las versiones x86-64 funcionan en cualquier CPU x86 de 64 bits, incluidas máquinas virtuales antiguas; cada versión se comprueba en una CPU básica emulada antes de publicarse.

Interfaz web y de terminal en 16 idiomas.

- **Alertas de tráfico (Enterprise, MSP):** correo y webhook (JSON, WeCom, DingTalk, Feishu o Slack) cuando una de las direcciones con más tráfico sube o baja bruscamente.
- **Informes programados (Enterprise, MSP):** el informe del día, la semana o el mes anterior por correo, a una hora elegida.
- **Copia de seguridad a S3:** traffic66 se respalda en Amazon S3 o en un almacenamiento compatible con S3 sin detenerse; con una frase de contraseña, cada copia se cifra antes de salir de esta máquina.

## Inicio rápido

1. Descargue el archivo para su sistema: [Releases](https://github.com/githubflyideas/traffic66/releases/latest): `traffic66-linux-amd64.tar.gz`, `traffic66-linux-arm64.tar.gz`, `traffic66-darwin-arm64.tar.gz`, `traffic66-darwin-amd64.tar.gz`, `traffic66-windows-amd64.zip`.
2. Descomprímalo y ejecute el programa:

```
tar xzf traffic66-linux-amd64.tar.gz
cd traffic66-linux-amd64
./traffic66
```

Windows: descomprima `traffic66-windows-amd64.zip` y ejecute `traffic66.exe` (basta con doble clic).

macOS: primero ejecute `xattr -dr com.apple.quarantine .` en la carpeta.

Descargue `SHA256SUMS` en la misma carpeta que el archivo y compruébelo: `sha256sum -c SHA256SUMS --ignore-missing`; actualizar, volver atrás y proxy inverso, en el [manual](MANUAL.es.md#12-install-upgrade-reverse-proxy-monitoring).

Después:

- Interfaz web: `https://<IP del servidor>:8066`. Escucha en todas las interfaces de red.
- Inicio de sesión: usuario `admin`, contraseña `traffic66`. El primer inicio de sesión obliga a poner una contraseña nueva.
- Haga que sus equipos envíen a la IP del servidor: sFlow UDP 6343, NetFlow v5/v9 UDP 2055, IPFIX UDP 4739 (todas las interfaces; cada puerto acepta todos los protocolos).
- Justo después de arrancar es normal no ver datos un momento: un equipo aparece en **Configuración** segundos después de su primer paquete y los gráficos van un minuto por detrás. NetFlow v9/IPFIX necesitan antes la plantilla del equipo; los registros de un equipo que aún no ha enviado su tasa de muestreo se retienen hasta 5 minutos (`-sampling-wait`) y luego se cuentan como 1:1.
- Requisitos: nada que instalar. No exponga la interfaz web directamente a Internet: úsela en la red interna o detrás de un proxy inverso con HTTPS. HTTPS también se puede activar en la propia página (Ajustes → Certificado SSL): los certificados autofirmados y subidos son gratuitos; los automáticos de Let's Encrypt son una función de registro y necesitan que el dominio apunte a este servidor y que los puertos 80 y 443 lleguen a él. Una instalación nueva arranca con HTTPS y un certificado autofirmado; cambie a HTTP en texto plano en Ajustes → Certificado SSL, o inicie con `-http` para forzar texto plano en esa ejecución. Una instalación existente conserva su modo actual al actualizar. El navegador avisará del certificado autofirmado; continúe de todos modos.

## Apunte sus equipos aquí

Cambie 192.168.1.10 por la dirección de la máquina que ejecuta traffic66. Un muestreo 1:1000 es un buen comienzo en enlaces gigabit; en un enlace pequeño o un cortafuegos, envíe sin muestreo si el equipo lo permite. Son configuraciones de ejemplo de la documentación de cada fabricante; revíselas contra su versión de firmware.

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

**pfSense**: instale el paquete softflowd y en **Services > softflowd** elija la interfaz, host 192.168.1.10, puerto 2055, versión 9. En pfSense Plus también está **Firewall > Packet Flow Data (pflow)**.

**OPNsense**: en **Reporting > NetFlow** elija las interfaces, versión 9, destino 192.168.1.10:2055 y pulse Apply.

## Comandos habituales

El uso normal no necesita parámetros: basta ejecutar `./traffic66`. Las opciones siguientes son solo para casos especiales.

- `./traffic66`  
  Arrancar con los valores por defecto de arriba.

- `./traffic66 -addr :9000`  
  Interfaz web en el puerto 9000 en lugar de 8066.

- `./traffic66 -listen sflow=:6343,netflow=:9995,ipfix=:4739`  
  Cambiar los puertos de los colectores (aquí NetFlow en 9995).

- `./traffic66 -addr 192.168.1.10:8066 -listen sflow=192.168.1.10:6343,netflow=192.168.1.10:2055,ipfix=192.168.1.10:4739`  
  Escuchar solo en una dirección IP en lugar de en todas las interfaces.

- `./traffic66 -data /var/lib/traffic66`  
  Guardar los datos en otro directorio (por defecto: `traffic66-data` junto al programa).
- `./traffic66 -min-free auto`  
  Mantener espacio libre en el disco de datos; primero se quita el detalle de flujos más antiguo y quedan los resúmenes (`0` lo desactiva).

- `./traffic66 passwd`  
  Fijar o restablecer la contraseña de admin (añada `-data DIR` si usa uno).

- `traffic66.exe interfaces`  
  Windows: listar las tarjetas de red (nombre y número).

- `traffic66.exe -capture Wi-Fi`  
  Windows: analizar el tráfico propio de este PC en esa tarjeta (nombre o número). Requiere Npcap (npcap.com).

- `./traffic66 interfaces`  
  Linux, macOS: listar las tarjetas de red.

- `sudo ./traffic66 -capture eth0`  
  Linux: analizar el tráfico propio de esta máquina en eth0 (macOS: `-capture en0`).

- `./traffic66 tui`  
  Interfaz de terminal en la máquina de traffic66.

- `TRAFFIC66_PASSWORD='your-password' ./traffic66 tui -server http://192.168.1.10:8066 -user admin`  
  Interfaz de terminal conectada a un traffic66 remoto.

- `./traffic66 demo`  
  Probarlo con equipos simulados. El primer arranque genera antes un día de historial simulado y el mismo día de la semana pasada (unos segundos, más en discos lentos) y después abre la interfaz web.

- `./traffic66 backup`  
  Copia de seguridad del directorio de datos (detenga traffic66 antes; copia comprobada).

- `./traffic66 -s3-bucket BUCKET -s3-every 24h`  
  Copia de seguridad a S3 en funcionamiento (véase el manual; `TRAFFIC66_S3_PASSPHRASE` cifra).

- `./traffic66 restore ARCHIVO`  
  Restaurar una copia (`-check ARCHIVO` solo comprueba). Añada `-data DIRECTORIO` solo si usa un directorio de datos personalizado.

## Capturas de pantalla

<img src="images/overview.png" alt="Resumen" width="49%"> <img src="images/topn.png" alt="TOP" width="49%">

<img src="images/billing.png" alt="Facturación" width="100%">

<img src="images/geo.png" alt="Geografía y redes" width="49%"> <img src="images/interfaces.png" alt="Verificación de interfaces" width="49%">

<img src="images/tui-top.png" alt="TUI" width="49%">

<img src="images/paths.png" alt="Rutas de flujo" width="49%"> <img src="images/findings.png" alt="Hallazgos" width="49%">

## Manual completo

En la interfaz web: **Ayuda** en el menú. En GitHub: [MANUAL.es.md](MANUAL.es.md)

16 idiomas. Gratis para uso no comercial; una empresa puede evaluarlo menos de 32 días y después necesita una licencia comercial ([licencia](../LICENSING.md)).

- **Gratis**: uso no comercial (personal, centros educativos, organizaciones benéficas, investigación, administración pública) y la evaluación por una empresa durante menos de 32 días. Cualquier otro uso requiere una licencia comercial. Detalles: [LICENSING.md](../LICENSING.md).

| | Gratis | Standard | Enterprise | MSP |
|---|---|---|---|---|
| Recogida de flujos, Resumen, TOP, detalle del tráfico, registros de flujo, rutas de flujo, Geo y redes, inteligencia de amenazas, pcap sin conexión | ✓ | ✓ | ✓ | ✓ |
| Copia de seguridad a S3 en funcionamiento (cifrado opcional antes de salir de esta máquina) | ✓ | ✓ | ✓ | ✓ |
| Cuentas | 3 | 10 | ilimitadas | ilimitadas |
| Informes y páginas | marca «traffic66 SIN REGISTRAR» | sin marca | sin marca | sin marca |
| Uso en producción por una empresa | – (solo evaluación, menos de 32 días) | ✓ | ✓ | ✓ |
| Hallazgos, Facturación (por línea de producto, pool de facturación, grupo de IP o IP única; precios por percentil 95 y volumen con importes; exportación, estados mensuales), Comprobación de interfaces, Inventario | – | – | ✓ | ✓ |
| Facturación a clientes (clientes, contratos, facturas congeladas) y coste de tránsito (proveedores, enlaces, contratos de coste, margen, extractos de proveedores) | – | – | ✓ | ✓ |
| Cuentas de solo lectura, gráficos incrustados, su propio logotipo | – | – | ✓ | ✓ |
| Inicio de sesión con LDAP / Active Directory, syslog a un SIEM | – | – | ✓ | ✓ |
| Alertas de tráfico por correo y webhook, informe programado por correo | – | – | ✓ | ✓ |
| Marca blanca (su propio nombre de producto) | – | – | – | ✓ |
| Precio | gratis | consultar | consultar | consultar |

Licencia por suscripción o perpetua. Para comprar, envíe el número de instalación que aparece al pie de cada página a route66traffic66@gmail.com.
