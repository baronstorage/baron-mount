# Baron Mount

**Your Google Drive as a disk on your computer, in a few clicks.**
A guided app that mounts *My Drive* or a *shared drive* as a drive letter on Windows (or a folder on Linux), using [Rclone](https://rclone.org) under the hood. No command line, no config menus.

[Português abaixo](#português)

> **Preview.** Tested on Windows: preparing, sign-in, picking a drive, mounting, and the Windows service mode. Tested on a Linux server: server mode and the systemd service. Installing/uninstalling on Windows and running as root on Linux are still being tested. Please report problems in [Issues](../../issues).

## What it does

1. **Prepares the computer.** Downloads Rclone v1.76.0 from the official site (`downloads.rclone.org`) and checks it against the SHA-256 list published there. On Windows it also installs WinFsp (the component that creates the disk) through `winget`, or from WinFsp's official installer, only if its digital signature is valid.
2. **Connects your Google account.** Your browser opens Google's sign-in page. Your password is typed on Google's site, never in the app. The app can guide you, step by step, through creating your own Google access key first (see [Your own Google access key](#your-own-google-access-key)).
3. **Asks what to mount.** My Drive, one of your shared drives picked from a list, or a single folder: paste the folder's link and the disk opens straight into it.
4. **Asks how to mount.** Drive letter, disk name, and type of use. Advanced settings show 21 Rclone options in plain language, with examples and validation, plus a "Test the mount" button and the full command line.
5. **Mounts and keeps it ready.** The disk stays mounted after you close the window and, if you want, comes back when you sign in to the computer.

Other things it does:
- Edit a disk later (name, letter, cache, options); if the change fails to mount, it rolls back.
- Use an Rclone you already have, or choose where the app keeps its own.
- English and Portuguese in the same app.
- **Optional (Windows and Linux):** mount as a service (Windows service or systemd), so the disk is available before anyone signs in (servers, Plex/Jellyfin running as a service, scheduled backups). The app tests the mount first and only creates the service if it works. Turning the disk off stops **and** removes the service.

All disks use a full local cache and keep the folder list (the drive reports changes every 15 s), so Windows Explorer stays responsive on drives with many folders and files:
`--vfs-cache-mode full --vfs-cache-max-age 24h --dir-cache-time 1000h --poll-interval 15s --vfs-refresh`

| Type of use | Extra |
|---|---|
| Standard | cache up to 10 GB |
| Large files | cache up to 20 GB |
| Read only | `--read-only`, cache up to 10 GB |

Any option you fill in yourself overrides these defaults.

## Download

Get the latest `.zip` from [Releases](../../releases), unzip it and run `BaronMount.exe`. It runs straight from the file, no installation needed. If you want, click **Install** in the app: it adds Start menu and desktop shortcuts and an entry in **Installed apps** (no administrator needed), where you can uninstall it. When uninstalling you choose whether to keep your disks and accounts (reopening the app brings them back) or remove everything; your files always stay in your drives.

The app is not digitally signed yet, so Windows may show "Windows protected your PC". Click **More info → Run anyway**.

## Linux server (no screen)

Baron Mount also runs on a Linux server without a screen (VPS, home server, NAS). You use the app in **your own computer's browser**, through an SSH tunnel, and each disk can start with Linux as a **systemd service**, even when nobody is logged in.

**1. On the server:** install FUSE and download Baron Mount (`baron-mount-linux` for Intel/AMD, `baron-mount-linux-arm64` for ARM) from [Releases](../../releases):

```bash
sudo apt install fuse3          # Debian/Ubuntu. Fedora: sudo dnf install fuse3
sudo install -m 755 baron-mount-linux /usr/local/bin/baron-mount
baron-mount lang en             # language of the messages: en or pt
baron-mount server
```

**2. On your computer:** `baron-mount server` prints an `ssh` command with your user and server address already filled in. Run it on your computer (Windows: PowerShell; Mac/Linux: Terminal) and keep it open:

```bash
ssh -L 53680:127.0.0.1:53680 -L 53682:127.0.0.1:53682 user@your-server
```

Then open the address it printed (`http://127.0.0.1:53680/#t=...`) in your browser. Port 53682 is for the Google sign-in page: when the app asks you to sign in, click **Open the sign-in page** and it opens in your browser through the tunnel.

**3. Create the disk:** pick the account, the drive and the folder (e.g. `/mnt/drive`). On a server, **Start with Linux (systemd service)** comes checked. The app tests the mount before creating the service. When the browser shows "Done", you can close the tunnel and stop `baron-mount server` (Ctrl+C): the disk keeps working and comes back after a reboot.

- As **root**, the service is a system service (`/etc/systemd/system/baron-mount-<id>.service`) and the disk is visible to other users, such as Plex or Jellyfin (`--allow-other`).
- As a **regular user**, it is a user service (`~/.config/systemd/user/`). For it to start at boot without a login, systemd needs "linger"; if it is not allowed, the app shows the command: `sudo loginctl enable-linger <user>`.
- If Rclone crashes, systemd remounts the disk after 15 seconds.

**Commands** (messages follow `baron-mount lang`, or `--lang en|pt` for a single command):

| Command | What it does |
|---|---|
| `baron-mount server [--port N]` | the app in your browser through the SSH tunnel (default port 53680) |
| `baron-mount list` | disks, folder, account, mode and status |
| `baron-mount start <disk>` | turns a disk on (ID or folder, as shown by `list`) |
| `baron-mount stop <disk>` | turns it off; a service is stopped **and removed** |
| `baron-mount remove <disk>` | turns it off and removes it (files stay in the drive) |
| `baron-mount logs <disk>` | end of the disk log |
| `baron-mount lang en\|pt` | language of the messages (saved) |
| `baron-mount version` / `help` | version / help |

Useful systemd commands: `systemctl status baron-mount-<id>` (as root) or `systemctl --user status baron-mount-<id>` (regular user); logs also in `journalctl -u baron-mount-<id>` (add `--user` for a regular user).

### Without sudo (seedbox, shared server)

The same `baron-mount-linux` file runs as a regular user, with no sudo and nothing installed on the system: Rclone is downloaded into your own folder (`~/.config/baron-mount/bin`). The server must already have FUSE (`fusermount3` or `fusermount`); most seedboxes that allow `rclone mount` do. If it is missing, the app says so.

```bash
mkdir -p ~/bin
curl -L -o ~/bin/baron-mount https://github.com/baronstorage/baron-mount/releases/download/v0.12.0/baron-mount-linux
chmod +x ~/bin/baron-mount
~/bin/baron-mount lang en
~/bin/baron-mount server --port 53699
```

- On a shared server, another user may already be using the default port: pick any free port with `--port` (the `ssh` command the app prints uses it).
- Pick a mount folder inside your home (e.g. `~/drive`) and **uncheck** "Start with Linux (systemd service)": shared servers usually do not allow systemd for users.
- `baron-mount start <disk>` mounts the disk and returns; the disk stays mounted after the command ends and after you log out.
- To mount it again after the server restarts, add a line to your crontab (`crontab -e`), using the disk ID shown by `baron-mount list`:

```bash
@reboot sleep 60 && $HOME/bin/baron-mount start <disk>
```

Checked as a regular user, without sudo, on 2026-12-10: download of Rclone, mount, and the disk staying mounted after `start` ends. Not yet checked on a real seedbox or with the crontab line after a restart.

## Your own Google access key

To talk to Google Drive, Rclone needs an access key (a *client ID* and a *client secret*). When you add an account, choose **Create my own key now** and the app walks you through it in 6 short steps, one per screen: create a project in Google Cloud, enable the Google Drive API, register your app (any name you like), fill in its Branding page, publish it, and create the key. Each step has a button that opens the right Google page and a real picture of that page with every click numbered, and gives you a **Copy** button for anything you need to paste. The app checks the key you paste before going on, then opens Google's sign-in.

- It is free and you only do it once: a second account can reuse the same key.
- The client secret stays on your computer, in the app's `rclone.conf`. It is not written to the logs and is not sent anywhere except to Google.
- With your own key, Google shows a warning that it has not verified the app. That is expected: the app is yours. Click **Advanced**, then **Go to … (unsafe)**, then **Continue** at the bottom of the next page (the sign-in screen shows these three pictures).
- The app must be published: without that, Google refuses the sign-in with *Error 403: access_denied*, even for the project's owner.
- Google only enables the **Publish app** button after the app's **Branding** page has a home page, a privacy policy and an authorized domain. The guide gives you all three ready to copy: this project's page, its [privacy policy](PRIVACY.md) and `github.com`.
- When creating the key, choose the type **Desktop app**. A **Web application** key does not work: Google answers the sign-in with *Error 400: redirect_uri_mismatch*.
- On a server, the Google pages open in your own computer's browser.

The steps are a shortened version of Rclone's [Making your own client_id](https://rclone.org/drive/#making-your-own-client-id), and were checked end to end with a real Google account, in English and in Portuguese, on 2026-12-08. Google changes its console from time to time: if a step no longer matches what you see, please open an [issue](../../issues).

## Mount a folder by its link

In "What do you want to mount?", choose **A folder, by its link**, open the folder in Google Drive, copy the address from the browser and paste it. It works for a folder in My Drive, in a shared drive, or shared with the account. The app asks Google for the folder's name, checks that the account can see it, and mounts the disk straight into that folder (Rclone's `--drive-root-folder-id`).

## Advanced: service account and read-only access

Under **Advanced options** when you add an account (new in 0.12.0):

- **Service account ("robot"):** instead of signing in, choose the service account's JSON key file. There is no browser sign-in and no access key to create. A service account has no My Drive of its own: add its e-mail as a member of the shared drive (in Google Drive, under "Shared drives", click the three dots (⋮) of the drive, then "Manage members"); if it has no drive yet, the app shows these steps with the e-mail ready to copy. The JSON content goes into the app's `rclone.conf` (`service_account_credentials`) and is never written to the logs. Delete the JSON file you downloaded once the account is added.
- **Read only:** the app asks Google only for read access (`drive.readonly`) and every disk of that account is mounted with `--read-only`. Even if something tries to write, Google itself refuses it.

Checked with a real service account on a Linux server on 2026-12-10 (list, mount, write and delete, folder by link, read-only, missing or deleted account). Not yet checked: read-only with a normal sign-in, service mode with a service account, and Windows.

## Good to know

- You need an internet connection to open files; the disk shows what is in the cloud and keeps a temporary cache on your computer.
- Mounting a drive does **not** change how much space your Google account has. The disk uses the space of the drive you mount.
- Rclone warns that its default Google access key, shared by all Rclone users, is being turned off during 2026, and Google already refuses sign-ins with it at times (*Error 403: rate_limit_exceeded*, "the app has reached its sign-in rate limit"). That is why the app recommends creating your own key and guides you through it.
- Privacy: the app only talks to Google (your files and the e-mail of the connected account), to `downloads.rclone.org` and to WinFsp's GitHub (for the downloads). No telemetry.

## Where things are kept

| | Windows | Linux |
|---|---|---|
| App folder | `%LOCALAPPDATA%\BaronMount` | `~/.config/baron-mount` |
| Sign-ins | `rclone.conf` in the app folder (your own Rclone config is left alone) | same |
| Disks and accounts | `state.json` in the app folder | same |
| Logs | `baron-mount.log` and `logs\disk-*.log` | same |
| Service mode | `C:\Program Files\BaronMount` (admin-only) | systemd unit `baron-mount-<id>.service` |

## Build from source

Go 1.22 or newer, standard library only. The icon and version info of the `.exe` are added with [go-winres](https://github.com/tc-hib/go-winres) when it is installed (`WINRES=/path/to/go-winres ./build.sh`).

```bash
./build.sh
```

Creates `dist/BaronMount.exe` (Windows, 64-bit) and `dist/baron-mount-linux`.

## Credits and license

Built on [Rclone](https://rclone.org) (MIT) and [WinFsp](https://winfsp.dev). Not affiliated with Google, Rclone or WinFsp. "Google Drive" is a trademark of Google LLC.

MIT License. Made by [Baron Storage](https://baronstorage.com/en?utm_source=github&utm_medium=readme&utm_campaign=baron-mount).

---

## Português

**Seu Google Drive como um disco do computador, em poucos cliques.**
O Baron Mount monta o *Meu Drive* ou um *drive compartilhado* como uma letra no Windows (ou uma pasta no Linux), usando o [Rclone](https://rclone.org) por baixo. Sem linha de comando e sem menus de configuração.

> **Prévia.** Testado no Windows: preparo, login, escolha do drive, montagem e o modo serviço do Windows. Testado em servidor Linux: o modo servidor e o serviço do systemd. Instalar/desinstalar no Windows e o uso como root no Linux ainda estão em teste. Problemas podem ser relatados em [Issues](../../issues).

**Como funciona:** o programa baixa o Rclone oficial (versão 1.76.0, conferida pelo SHA-256) e o WinFsp. Depois abre o login do Google no navegador (a senha nunca é digitada no programa), lista seus drives, pergunta a letra e o tipo de uso e deixa o disco montado. Ele também volta sozinho quando você entra no computador, se você quiser. Em "Configuração avançada" estão 21 parâmetros do Rclone explicados, com exemplos, o botão "Testar a montagem" e o comando completo.

**Sua própria chave de acesso do Google:** o Rclone avisa que a chave padrão dele, dividida entre todos os usuários, será desligada durante 2026, e o Google já recusa logins com ela às vezes (*Erro 403: rate_limit_exceeded*, "o app atingiu o limite de taxa de login"). Por isso, ao entrar numa conta, o programa recomenda **Criar a minha chave agora** e guia você em 6 passos curtos, um por tela: criar o projeto no Google Cloud, ativar a API do Google Drive, cadastrar o app (com o nome que você quiser), preencher a página "Branding", publicar o app e criar a chave (do tipo **App para computador**; a do tipo "Aplicativo da Web" não funciona e dá *Erro 400: redirect_uri_mismatch*). Cada passo tem um botão que abre a página certa do Google, a imagem real da página com cada clique numerado e o botão **Copiar** para o que precisa ser colado. É grátis e só se faz uma vez (a segunda conta usa a mesma chave). A chave secreta fica só no seu computador. Para liberar o botão **Publicar app**, o Google pede página inicial, política de privacidade e domínio na página "Branding": o guia entrega os três prontos para copiar (a página deste projeto, a [política de privacidade](PRIVACY.md) e `github.com`). Sem publicar, o Google recusa o login (*Erro 403: access_denied*), mesmo para o dono do projeto. No login, o Google avisa que não verificou o app (é esperado: o app é seu): clique em **Avançado**, **Acessar … (não seguro)** e, na tela seguinte, desça e clique em **Continuar**. Os passos são uma versão curta do guia do Rclone e foram testados de ponta a ponta numa conta Google real, em português e em inglês, em 08/12/2026; se algum não bater com a tela do Google, avise em [Issues](../../issues).

**Montar uma pasta pelo link:** em "O que você quer montar?", escolha **Uma pasta, pelo link**, abra a pasta no Google Drive, copie o endereço do navegador e cole. Serve para pasta do Meu Drive, de um drive de equipe ou compartilhada com a conta. O disco abre direto nessa pasta.

**Opções avançadas (novidade da 0.12.0):** ao entrar numa conta, em "Opções avançadas":
- **Conta de serviço ("robô"):** em vez de fazer login, escolha o arquivo JSON da chave do robô. Não tem login pelo navegador nem chave para criar. O robô não tem Meu Drive: adicione o e-mail dele como participante do drive de equipe (no Google Drive, em "Drives compartilhados", clique nos três pontinhos (⋮) do drive e em "Gerenciar participantes"); se ele ainda não tiver drive, o programa mostra esse passo a passo com o e-mail pronto para copiar. O conteúdo do JSON vai para o `rclone.conf` do programa e nunca aparece nos registros. Depois de adicionar a conta, apague o arquivo JSON baixado.
- **Somente leitura:** o programa pede ao Google só acesso de leitura (`drive.readonly`) e todo disco dessa conta é montado com `--read-only`. Mesmo que algo tente gravar, o próprio Google recusa.

Testado com um robô de verdade num servidor Linux em 10/12/2026. Ainda não testado: somente leitura com login normal, modo serviço com robô e Windows.

**Download:** baixe o `.zip` em [Releases](../../releases), descompacte e abra o `BaronMount.exe`. Ele funciona direto do arquivo, sem instalar. Se quiser, clique em **Instalar** no programa: ele cria atalho no Menu Iniciar e na Área de Trabalho e aparece em **Aplicativos instalados** (sem pedir administrador), onde dá para desinstalar. Como o programa ainda não tem assinatura digital, o Windows pode avisar "O Windows protegeu o computador". Clique em **Mais informações → Executar assim mesmo**.

**Importante:**
- Montar o drive **não** aumenta o espaço da sua conta Google. O disco usa o espaço do drive montado.
- Para abrir os arquivos é preciso internet; o programa guarda um cache temporário no computador.
- Não tem telemetria: o programa só conversa com o Google, com o site do Rclone e com o GitHub do WinFsp.

### Servidor Linux (sem tela)

O Baron Mount também roda em servidor Linux sem tela (VPS, servidor em casa, NAS). Você usa o programa **no navegador do seu computador**, por um túnel SSH, e cada disco pode subir com o Linux como **serviço do systemd**, mesmo sem ninguém entrar.

**1. No servidor:** instale o FUSE e baixe o Baron Mount (`baron-mount-linux` para Intel/AMD, `baron-mount-linux-arm64` para ARM) em [Releases](../../releases):

```bash
sudo apt install fuse3          # Debian/Ubuntu. Fedora: sudo dnf install fuse3
sudo install -m 755 baron-mount-linux /usr/local/bin/baron-mount
baron-mount lang pt             # idioma das mensagens: pt ou en
baron-mount server
```

Os comandos são em inglês; as mensagens saem no idioma escolhido. Servidor fora do Brasil costuma vir em inglês: `baron-mount lang pt` resolve.

**2. No seu computador:** o `baron-mount server` mostra um comando `ssh` já com o seu usuário e o endereço do servidor. Rode no seu computador (Windows: PowerShell; Mac/Linux: Terminal) e deixe aberto:

```bash
ssh -L 53680:127.0.0.1:53680 -L 53682:127.0.0.1:53682 usuario@seu-servidor
```

Depois abra no navegador o endereço que ele mostrou (`http://127.0.0.1:53680/#t=...`). A porta 53682 é a da página de login do Google: quando o programa pedir o login, clique em **Abrir a página de login** e ela abre no seu navegador pelo túnel.

**3. Crie o disco:** escolha a conta, o drive e a pasta (ex.: `/mnt/drive`). No servidor, **Subir com o Linux (serviço do systemd)** já vem marcado. O programa testa a montagem antes de criar o serviço. Quando aparecer "Pronto", pode fechar o túnel e encerrar o `baron-mount server` (Ctrl+C): o disco continua funcionando e volta sozinho depois de reiniciar.

- Como **root**, vira serviço do sistema (`/etc/systemd/system/baron-mount-<id>.service`) e o disco fica visível para outros usuários, como o Plex ou o Jellyfin (`--allow-other`).
- Como **usuário comum**, vira serviço do usuário (`~/.config/systemd/user/`). Para subir no boot sem login, o systemd precisa do "linger"; se ele não estiver liberado, o programa mostra o comando: `sudo loginctl enable-linger <usuario>`.
- Se o Rclone cair, o systemd monta de novo em 15 segundos.

**Comandos** (as mensagens seguem o `baron-mount lang`, ou `--lang pt|en` só naquele comando):

| Comando | O que faz |
|---|---|
| `baron-mount server [--port N]` | o programa no seu navegador pelo túnel SSH (porta padrão 53680) |
| `baron-mount list` | discos, pasta, conta, modo e situação |
| `baron-mount start <disco>` | liga um disco (ID ou pasta, como aparece no `list`) |
| `baron-mount stop <disco>` | desliga; se for serviço, para **e remove** o serviço |
| `baron-mount remove <disco>` | desliga e tira da lista (os arquivos ficam no drive) |
| `baron-mount logs <disco>` | fim do registro do disco |
| `baron-mount lang pt\|en` | idioma das mensagens (fica guardado) |
| `baron-mount version` / `help` | versão / ajuda |

Comandos úteis do systemd: `systemctl status baron-mount-<id>` (root) ou `systemctl --user status baron-mount-<id>` (usuário comum); o registro também sai em `journalctl -u baron-mount-<id>` (com `--user` para usuário comum).

### Sem sudo (seedbox, servidor dividido)

O mesmo arquivo `baron-mount-linux` roda como usuário comum, sem sudo e sem instalar nada no sistema: o Rclone é baixado para a sua própria pasta (`~/.config/baron-mount/bin`). O servidor precisa já ter o FUSE (`fusermount3` ou `fusermount`); a maioria dos seedboxes que permitem `rclone mount` tem. Se faltar, o programa avisa.

```bash
mkdir -p ~/bin
curl -L -o ~/bin/baron-mount https://github.com/baronstorage/baron-mount/releases/download/v0.12.0/baron-mount-linux
chmod +x ~/bin/baron-mount
~/bin/baron-mount lang pt
~/bin/baron-mount server --port 53699
```

- Em servidor dividido, outro usuário pode estar usando a porta padrão: escolha qualquer porta livre com `--port` (o comando `ssh` que o programa mostra já sai com ela).
- Escolha uma pasta dentro da sua pasta pessoal (ex.: `~/drive`) e **desmarque** "Subir com o Linux (serviço do systemd)": servidor dividido costuma não liberar o systemd para usuários.
- `baron-mount start <disco>` monta o disco e termina; o disco continua montado depois que o comando acaba e depois que você sai do SSH.
- Para montar de novo quando o servidor reiniciar, ponha uma linha no seu crontab (`crontab -e`), com o ID do disco que aparece no `baron-mount list`:

```bash
@reboot sleep 60 && $HOME/bin/baron-mount start <disco>
```

Testado como usuário comum, sem sudo, em 10/12/2026: download do Rclone, montagem e o disco continuando montado depois que o `start` termina. Ainda não testado num seedbox de verdade nem a linha do crontab depois de reiniciar.

Licença MIT. Feito pelo [Barão Drivers](https://baraodrivers.com/?utm_source=github&utm_medium=readme&utm_campaign=barao-montador).
