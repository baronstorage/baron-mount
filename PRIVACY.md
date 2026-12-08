# Baron Mount: privacy policy

*Last updated: 7 December 2026. [Português abaixo](#português).*

Baron Mount is a program that runs on your own computer. It mounts your Google Drive as a disk, using [Rclone](https://rclone.org). There is no Baron Mount server: nothing you do in the program is sent to its authors.

## What the program accesses

- **Your Google Drive files and folders**, so they can appear as a disk. They travel only between your computer and Google.
- **The e-mail address of the Google account you connect**, to show which account each disk uses.
- **The list of your shared drives and the name of a folder you paste a link to**, so you can pick what to mount.

## Where your data is kept

Everything stays on your computer, in the program's folder:

- the sign-in that Google gives to the program (an access token), and your own Google access key if you created one, in `rclone.conf`;
- your disks and accounts, in `state.json`;
- log files and the temporary cache of the files you open.

Uninstalling with "remove everything" deletes these files. You can also revoke the program's access at any time in your Google account, under **Security → Third-party apps and services**.

## Who the program talks to

- **Google**, for your files and the items above.
- **downloads.rclone.org**, to download Rclone.
- **Windows' package manager (`winget`) or WinFsp's download page on GitHub** (Windows only), to install WinFsp.

The program has no telemetry, no analytics, no advertising identifiers, and does not share data with anyone. The link to the Baron Storage / Barão Drivers website opens in your browser only if you click it.

## Your own Google access key

If you create your own Google access key (your own Google Cloud project), that project belongs to you and is governed by your agreement with Google. Baron Mount's authors have no access to it.

## Contact

Questions and requests: open an issue at https://github.com/baronstorage/baron-mount/issues.

---

## Português

*Atualizada em 7 de dezembro de 2026.*

O Baron Mount é um programa que roda no seu próprio computador. Ele monta o seu Google Drive como um disco, usando o [Rclone](https://rclone.org). Não existe servidor do Baron Mount: nada do que você faz no programa é enviado aos autores.

**O que o programa acessa:** os arquivos e pastas do seu Google Drive, para aparecerem como disco (eles trafegam só entre o seu computador e o Google); o e-mail da conta Google conectada, para mostrar qual conta cada disco usa; a lista dos seus drives compartilhados e o nome da pasta cujo link você colar.

**Onde os dados ficam:** tudo fica no seu computador, na pasta do programa: o login que o Google entrega ao programa e a sua chave de acesso do Google, se você criou uma (`rclone.conf`); os seus discos e contas (`state.json`); os registros e o cache temporário dos arquivos abertos. Desinstalar com "remover tudo" apaga esses arquivos. Você também pode retirar o acesso do programa quando quiser, na sua conta Google, em **Segurança → Apps e serviços de terceiros**.

**Com quem o programa conversa:** com o Google (seus arquivos e os itens acima), com downloads.rclone.org (para baixar o Rclone) e, no Windows, com o gerenciador de pacotes do Windows (`winget`) ou com a página de downloads do WinFsp no GitHub, para instalar o WinFsp. Não há telemetria, estatísticas nem identificadores de publicidade, e nenhum dado é compartilhado. O link para o site do Baron Storage / Barão Drivers só abre no navegador se você clicar.

**Sua própria chave do Google:** se você criar a sua chave (o seu projeto no Google Cloud), o projeto é seu e segue o seu acordo com o Google. Os autores do Baron Mount não têm acesso a ele.

**Contato:** abra um pedido em https://github.com/baronstorage/baron-mount/issues.
