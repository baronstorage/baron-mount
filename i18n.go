package main

// Português e inglês no mesmo programa. As mensagens são escritas em
// português no código e traduzidas na hora de responder à tela, por trechos
// (o maior trecho primeiro), para que mensagens montadas de várias partes
// também saiam em inglês. Valores (letras, caminhos, parâmetros) não mudam.

import (
	"regexp"
	"sort"
	"strings"
	"sync"
)

var (
	idiomaMu        sync.RWMutex
	idiomaEscolhido string // "pt", "en" ou vazio (= idioma do sistema)
	idiomaSistema   = idiomaDoSistema()
)

func definirIdioma(i string) {
	idiomaMu.Lock()
	idiomaEscolhido = i
	idiomaMu.Unlock()
}

func idiomaAtual() string {
	idiomaMu.RLock()
	defer idiomaMu.RUnlock()
	if idiomaEscolhido == "pt" || idiomaEscolhido == "en" {
		return idiomaEscolhido
	}
	return idiomaSistema
}

func ingles() bool { return idiomaAtual() == "en" }

// Endereço do site no rodapé do programa, conforme o idioma.
func urlSite() string {
	if ingles() {
		return "https://baronstorage.com/en?utm_source=montador&utm_medium=app&utm_campaign=footer"
	}
	return "https://baraodrivers.com/?utm_source=montador&utm_medium=app&utm_campaign=rodape"
}

type trRegex struct {
	re *regexp.Regexp
	en string
}

// Mensagens com valor no meio: traduzidas por padrão, antes dos trechos.
var trPadroes = []trRegex{
	{regexp.MustCompile(`a letra (\S+) já está em uso neste computador`), "drive letter ${1} is already in use on this computer"},
	{regexp.MustCompile(`não achei o arquivo (\S+) nesse lugar`), "could not find the file ${1} in this place"},
	{regexp.MustCompile(`o arquivo precisa se chamar (\S+)`), "the file must be named ${1}"},
	{regexp.MustCompile(`o arquivo (\S+) não está na lista de conferência do Rclone`), "the file ${1} is not on the Rclone checksum list"},
	{regexp.MustCompile(`o parâmetro (\S+) não é aceito no modo serviço`), "the parameter ${1} is not accepted in service mode"},
	{regexp.MustCompile(`o parâmetro (\S+) tem caixinha própria \((.+?)\): use a caixinha`), "the parameter ${1} has its own box (${2}): use the box"},
	{regexp.MustCompile(`o parâmetro (\S+) é definido pelo programa e não pode ser repetido`), "the parameter ${1} is set by the program and cannot be repeated"},
	{regexp.MustCompile(`(.+?) não pode ser usado no modo serviço`), "${1} cannot be used in service mode"},
	{regexp.MustCompile(`valor inválido \((.*?)\) no parâmetro (\S+)`), "invalid value (${1}) in parameter ${2}"},
	{regexp.MustCompile(`: valor não aceito \((.*?)\)\. Exemplo do que se espera: `), ": value not accepted (${1}). Example of what is expected: "},
	{regexp.MustCompile(`o Google respondeu (\d+)`), "Google responded ${1}"},
	{regexp.MustCompile(`\(código (\d+)\)`), "(code ${1})"},
	{regexp.MustCompile(`^Conta Google (\d+)$`), "Google account ${1}"},
}

var trTrechos = [][2]string{
	// andamento
	{"o modo serviço não está disponível neste computador", "service mode is not available on this computer"},
	{"para o disco subir com o Linux sem ninguém entrar, rode uma vez no terminal: ", "for the disk to start with Linux without anyone signing in, run once in the terminal: "},
	{"este Linux não tem o systemd, então o modo serviço não funciona aqui", "this Linux has no systemd, so service mode does not work here"},
	{"não consegui criar a pasta dos serviços do systemd", "could not create the systemd services folder"},
	{"não consegui gravar o serviço do systemd", "could not write the systemd service"},
	{"o systemd recusou o serviço: ", "systemd refused the service: "},
	{"o Google respondeu ", "Google answered "},
	{"sem porta", "no port"},
	{"já está instalada uma versão mais nova", "a newer version is already installed"},
	{"não consegui copiar o programa para a pasta dele", "could not copy the program to its folder"},
	{"o Baron Mount instalado está aberto; feche a janela dele e tente de novo", "the installed Baron Mount is open; close its window and try again"},
	{"não consegui criar os atalhos do programa", "could not create the program shortcuts"},
	{"não consegui registrar o programa no Windows", "could not register the program in Windows"},
	{"a instalação só existe no Windows", "installing is only available on Windows"},
	{"não consegui remover o disco ", "could not remove disk "},
	{"Começando…", "Starting…"},
	{"Tudo pronto.", "All set."},
	{"Preparando o download do Rclone ", "Preparing the Rclone download "},
	{"Baixando o Rclone ", "Downloading Rclone "},
	{"Instalando o Rclone…", "Installing Rclone…"},
	{"Baixando o instalador oficial do WinFsp…", "Downloading the official WinFsp installer…"},
	{"Conferindo a assinatura digital do instalador…", "Checking the installer's digital signature…"},
	{"Instalando o WinFsp… O Windows vai pedir a sua permissão.", "Installing WinFsp… Windows will ask for your permission."},
	{"Preparando o login…", "Preparing sign-in…"},
	{"Abrindo o navegador para você entrar na conta Google…", "Opening the browser so you can sign in to your Google account…"},
	{"Entre na sua conta Google na janela do navegador que abriu e autorize o acesso.", "Sign in to your Google account in the browser window that opened and allow access."},
	{"Conferindo o acesso…", "Checking access…"},

	// caixinhas de parâmetros
	{"Pasta do cache", "Cache folder"},
	{"Onde ficam os arquivos temporários do disco. Em branco, o Rclone usa a pasta dele no seu usuário. Vale escolher um disco com espaço livre.", "Where the disk's temporary files are kept. If blank, Rclone uses its own folder in your user profile. Choose a drive with free space."},
	{"Limite do cache", "Cache limit"},
	{"Tamanho máximo do cache. Em branco: 10G, ou 20G no tipo Arquivos grandes.", "Maximum cache size. If blank: 10G, or 20G in Large files use."},
	{"Espaço livre mínimo no disco do cache", "Minimum free space on the cache drive"},
	{"O Rclone limpa o cache para tentar manter esse espaço livre.", "Rclone clears the cache to try to keep this much space free."},
	{"Tempo que um arquivo fica no cache", "How long a file stays in the cache"},
	{"Contado desde o último uso. Em branco: 24h.", "Counted from last use. If blank: 24h."},
	{"Espera antes de enviar um arquivo alterado", "Wait before uploading a changed file"},
	{"Depois de fechado o arquivo. Padrão do Rclone: 5s.", "After the file is closed. Rclone default: 5s."},
	{"Memória por arquivo aberto", "Memory per open file"},
	{"Padrão do Rclone: 16M. Valor maior ajuda vídeo, e gasta mais memória.", "Rclone default: 16M. A larger value helps video and uses more memory."},
	{"Leitura adiantada", "Read ahead"},
	{"Quanto o Rclone lê antes de você pedir, ao assistir vídeo.", "How much Rclone reads ahead of what you ask for, when watching video."},
	{"Tamanho do pedaço de leitura", "Read chunk size"},
	{"Padrão do Rclone: 128M.", "Rclone default: 128M."},
	{"Limite ao dobrar o pedaço de leitura", "Limit when doubling the read chunk"},
	{"Aceita também a palavra off (sem limite).", "Also accepts the word off (no limit)."},
	{"Tempo que a lista de pastas fica guardada", "How long the folder list is kept"},
	{"Em branco: 1000h. O drive avisa as mudanças, então a lista continua atualizada.", "If blank: 1000h. The drive reports changes, so the list stays up to date."},
	{"Intervalo para conferir mudanças no drive", "Interval to check the drive for changes"},
	{"Em branco: 15s. Precisa ser menor que o tempo da lista de pastas.", "If blank: 15s. Must be shorter than the folder list time."},
	{"Limite de velocidade", "Speed limit"},
	{"10M quer dizer 10 megabytes por segundo. Em branco: sem limite.", "10M means 10 megabytes per second. If blank: no limit."},
	{"Envios ao mesmo tempo", "Simultaneous uploads"},
	{"Padrão do Rclone: 4.", "Rclone default: 4."},
	{"Pedaço de envio ao Google", "Upload chunk size to Google"},
	{"Padrão do Rclone: 8M. Use 8M, 16M, 32M, 64M, 128M… Cada envio usa essa memória.", "Rclone default: 8M. Use 8M, 16M, 32M, 64M, 128M… Each upload uses this much memory."},
	{"Pedidos por segundo ao Google", "Requests per second to Google"},
	{"Limita os pedidos, para evitar bloqueio temporário por excesso.", "Limits requests to avoid a temporary block for making too many."},
	{"Carregar a lista de pastas ao montar", "Load the folder list when mounting"},
	{"O programa já liga isso em todos os discos.", "The program already turns this on for every disk."},
	{"Não ler a data de modificação", "Do not read the modification date"},
	{"Pode acelerar; os arquivos aparecem sem a data real.", "Can be faster; files show without their real date."},
	{"Ocultar Documentos, Planilhas e Apresentações Google", "Hide Google Docs, Sheets and Slides"},
	{"Esses arquivos não aparecem no disco.", "These files do not show on the disk."},
	{"Permitir baixar arquivo que o Google marcou como suspeito", "Allow downloading files Google flagged as suspicious"},
	{"Sem isso, o Google recusa o download desses arquivos.", "Without this, Google refuses to download these files."},
	{"Detalhe do registro", "Log detail"},
	{"Em branco: INFO. DEBUG registra tudo e serve para investigar problema.", "If blank: INFO. DEBUG logs everything and helps investigate problems."},
	{"Arquivo de registro", "Log file"},
	{"Caminho completo, com o nome do arquivo. Em branco, o registro fica na pasta do programa.", "Full path, including the file name. If blank, the log stays in the program folder."},
	{"Leitura e vídeo", "Reading and video"},
	{"Pastas e atualização", "Folders and refresh"},
	{"Envio e velocidade", "Upload and speed"},
	{"Arquivos do Google", "Google files"},
	{"Registro", "Logging"},

	// mensagens
	{"A mudança não funcionou e foi desfeita: ", "The change did not work and was undone: "},
	{" O disco ficou desligado; tente ligar de novo.", " The disk was left off; try turning it on again."},
	{"O teste falhou: ", "The test failed: "},
	{"Esse Rclone é ", "This Rclone is "},
	{". O programa foi testado com ", ". The program was tested with "},
	{"; se algo falhar, volte ao Rclone do programa.", "; if something fails, go back to the program's Rclone."},
	{". Confira os parâmetros extras.", ". Check the extra parameters."},
	{": escolha uma das opções da lista", ": choose one of the options in the list"},
	{": falta o nome do arquivo no fim. Exemplo: ", ": the file name is missing at the end. Example: "},
	{": informe o caminho completo. Exemplo: ", ": enter the full path. Example: "},
	{": não pode ficar dentro do próprio disco montado", ": cannot be inside the mounted disk itself"},
	{": o valor tem caractere que não pode", ": the value has a character that is not allowed"},
	{"a assinatura digital do instalador do WinFsp não pôde ser confirmada; nada foi instalado", "the WinFsp installer's digital signature could not be confirmed; nothing was installed"},
	{"a API do Google Drive não está ativada no seu projeto do Google Cloud. Refaça o passo 2 do guia da chave, espere um minuto e tente de novo.", "the Google Drive API is not enabled in your Google Cloud project. Redo step 2 of the key guide, wait a minute and try again."},
	{"a chave de acesso do Google usada não é válida (ou foi desligada). Se a chave é sua, confira se o ID do cliente e a chave secreta foram copiados da mesma credencial.", "the Google access key in use is not valid (or was turned off). If the key is yours, check that the client ID and the client secret were copied from the same credential."},
	{"a chave secreta parece incompleta; copie de novo pelo botão de copiar da página", "the client secret looks incomplete; copy it again with the copy button on the page"},
	{"a outra conta não tem chave própria guardada", "the other account has no own key saved"},
	{"a cópia do Rclone na pasta nova não confere; nada foi mudado", "the copy of Rclone in the new folder does not match; nothing was changed"},
	{"a parte com permissão de administrador terminou com erro", "the part with administrator permission ended with an error"},
	{"a pasta precisa estar vazia", "the folder must be empty"},
	{"a permissão de administrador foi negada", "administrator permission was denied"},
	{"argumento sem valor: ", "argument without value: "},
	{"aspas abertas e não fechadas nos parâmetros", "quotes opened and not closed in the parameters"},
	{"caminho de origem inválido", "invalid source path"},
	{"cancelado ou tempo esgotado esperando o login no Google", "canceled, or timed out waiting for the Google sign-in"},
	{"configuração do Rclone em formato inesperado", "Rclone configuration in an unexpected format"},
	{"conta inválida", "invalid account"},
	{"conta não encontrada", "account not found"},
	{"desligue os discos antes de mudar a pasta do Rclone: eles estão usando o Rclone de lá", "turn off the disks before changing the Rclone folder: they are using the Rclone there"},
	{"disco inválido", "invalid disk"},
	{"disco não encontrado", "disk not found"},
	{"drive de equipe inválido", "invalid shared drive"},
	{"cole o link da pasta", "paste the folder link"},
	{"não achei a pasta nesse link; abra a pasta no Google Drive e copie o endereço inteiro", "could not find the folder in this link; open the folder in Google Drive and copy the whole address"},
	{"esta conta Google não enxerga essa pasta; confira o link e se a pasta foi compartilhada com esta conta", "this Google account cannot see that folder; check the link and whether the folder was shared with this account"},
	{"o Google não deixou esta conta abrir essa pasta", "Google did not let this account open that folder"},
	{"resposta do Google que não entendi", "an answer from Google that I did not understand"},
	{"esse link é de um arquivo, não de uma pasta", "this link is for a file, not a folder"},
	{"pasta inválida", "invalid folder"},
	{"erro sem mensagem do Rclone", "error with no message from Rclone"},
	{"escolha onde o disco vai aparecer", "choose where the disk will appear"},
	{"escolha qual chave de acesso usar", "choose which access key to use"},
	{"escolha um tipo de uso", "choose a type of use"},
	{"escolha uma letra de D a Z", "choose a letter from D to Z"},
	{"escreva um nome para a conta", "write a name for the account"},
	{"espere a operação em andamento terminar", "wait for the current operation to finish"},
	{"essa conta ainda tem disco criado; remova o disco primeiro", "this account still has a disk; remove the disk first"},
	{"essa conta não enxerga mais esse drive de equipe.", "this account can no longer see this shared drive."},
	{"essa letra já está em uso neste computador", "this letter is already in use on this computer"},
	{"essa pasta já está sendo usada por outro disco", "this folder is already used by another disk"},
	{"esse arquivo não respondeu como o Rclone", "this file did not respond as Rclone"},
	{"esse destino está em uso agora, e o teste precisa dele livre. Ao salvar, o programa testa sozinho e desfaz a mudança se não montar", "this destination is in use now, and the test needs it free. When you save, the program tests on its own and undoes the change if it does not mount"},
	{"esse destino já está em uso ou a pasta não está vazia.", "this destination is already in use or the folder is not empty."},
	{"esse destino já está em uso por outro disco.", "this destination is already used by another disk."},
	{"esta versão do programa não traz chave própria", "this version of the program has no built-in key"},
	{"falha ao baixar o Rclone: ", "failed to download Rclone: "},
	{"falha ao baixar o WinFsp: ", "failed to download WinFsp: "},
	{"falta o FUSE. No Ubuntu ou Debian, rode no terminal: sudo apt install fuse3", "FUSE is missing. On Ubuntu or Debian, run in the terminal: sudo apt install fuse3"},
	{"falta o WinFsp, o componente do Windows que cria o disco. Volte à tela inicial e clique em Preparar.", "WinFsp is missing, the Windows component that creates the disk. Go back to the start screen and click Prepare."},
	{"falta o WinFsp, o componente do Windows que cria o disco", "WinFsp is missing, the Windows component that creates the disk"},
	{"falta preparar o computador; volte à tela inicial e clique em Preparar", "the computer is not prepared yet; go back to the start screen and click Prepare"},
	{"identificação do disco inválida", "invalid disk ID"},
	{"informe o caminho completo da pasta onde está o Rclone", "enter the full path of the folder where Rclone is"},
	{"informe o caminho completo da pasta, começando com /", "enter the full path of the folder, starting with /"},
	{"informe o caminho completo da pasta", "enter the full path of the folder"},
	{"já existe outro disco criado nesse destino", "there is already another disk at this destination"},
	{"já existe um disco criado nesse destino", "there is already a disk at this destination"},
	{"já existe um login do Rclone aberto neste computador. Feche-o e tente de novo.", "there is already an Rclone sign-in open on this computer. Close it and try again."},
	{"já existe uma operação em andamento; espere ela terminar", "there is already an operation in progress; wait for it to finish"},
	{"letra inválida", "invalid letter"},
	{"login sem código de acesso", "sign-in without an access code"},
	{"método não permitido", "method not allowed"},
	{"não achei o caminho do programa", "could not find the program path"},
	{"não consegui achar o instalador do WinFsp: ", "could not find the WinFsp installer: "},
	{"não consegui baixar a lista de conferência do Rclone: ", "could not download the Rclone checksum list: "},
	{"não consegui copiar o Rclone para a pasta nova: ", "could not copy Rclone to the new folder: "},
	{"não consegui criar a pasta do arquivo de registro", "could not create the log file folder"},
	{"não consegui criar a pasta do cache nesse lugar", "could not create the cache folder in this place"},
	{"não consegui criar essa pasta", "could not create this folder"},
	{"não consegui desligar o disco para aplicar a mudança: ", "could not turn off the disk to apply the change: "},
	{"não consegui iniciar o Rclone: ", "could not start Rclone: "},
	{"não consegui ler a configuração do Rclone", "could not read the Rclone configuration"},
	{"não consegui ligar o início automático: ", "could not turn on automatic start: "},
	{"não consegui parar e remover o serviço", "could not stop and remove the service"},
	{"não consegui proteger a pasta do serviço", "could not protect the service folder"},
	{"não consegui remover o serviço para aplicar a mudança: ", "could not remove the service to apply the change: "},
	{"o disco não ficou pronto em 40 segundos: ", "the disk was not ready within 40 seconds: "},
	{"não ficou pronto em 40 segundos: ", "not ready within 40 seconds: "},
	{"não use a pasta Downloads nem a pasta temporária: arquivos ali costumam ser apagados. Escolha uma pasta fixa", "do not use the Downloads folder or the temporary folder: files there are often deleted. Choose a permanent folder"},
	{"o Google limitou os pedidos desta chave por agora. Espere alguns minutos.", "Google is limiting requests from this key for now. Wait a few minutes."},
	{"o Google não aceitou o login guardado. Remova a conta e entre de novo.", "Google did not accept the saved sign-in. Remove the account and sign in again."},
	{"o Google não informou o e-mail", "Google did not provide the email"},
	{"o Rclone ainda não foi instalado; clique em Preparar", "Rclone is not installed yet; click Prepare"},
	{"o Rclone do programa ainda não foi baixado; clique em Preparar", "the program's Rclone has not been downloaded yet; click Prepare"},
	{"o Rclone do programa não confere com o oficial da versão testada; clique em Preparar para baixar de novo", "the program's Rclone does not match the official tested version; click Prepare to download it again"},
	{"o Rclone fez perguntas demais; configuração interrompida", "Rclone asked too many questions; setup stopped"},
	{"o Rclone não reconhece o parâmetro ", "Rclone does not recognize the parameter "},
	{"o Rclone pediu confirmação da chave padrão, mas ela não foi escolhida", "Rclone asked to confirm the default key, but it was not chosen"},
	{"o Rclone recusou a configuração: ", "Rclone refused the setup: "},
	{"o Rclone respondeu: ", "Rclone responded: "},
	{"o WinFsp não foi instalado (a permissão foi negada ou a instalação falhou)", "WinFsp was not installed (permission was denied or the installation failed)"},
	{"o Windows recusou a criação do serviço", "Windows refused to create the service"},
	{"o acesso foi negado na tela do Google. Se a chave é sua, confira se o app foi publicado (passo 5 do guia da chave).", "access was denied on the Google screen. If the key is yours, check that the app was published (step 5 of the key guide)."},
	{"o ID do cliente e a chave secreta não têm espaços: copie de novo, sem pedaços a mais", "the client ID and the client secret have no spaces: copy them again, with nothing extra"},
	{"o ID do cliente termina em .apps.googleusercontent.com; confira se copiou o ID inteiro", "the client ID ends in .apps.googleusercontent.com; check that you copied the whole ID"},
	{"os campos parecem trocados: o que termina em .apps.googleusercontent.com é o ID do cliente", "the fields look swapped: the one ending in .apps.googleusercontent.com is the client ID"},
	{"o arquivo do Rclone não confere com a lista oficial; nada foi instalado", "the Rclone file does not match the official list; nothing was installed"},
	{"o disco continua aparecendo; feche os programas que estão usando arquivos dele e tente de novo", "the disk still shows; close the programs using its files and try again"},
	{"o disco não montou: ", "the disk did not mount: "},
	{"o instalador do WinFsp não foi encontrado na página oficial", "the WinFsp installer was not found on the official page"},
	{"o login dessa conta está sem o código de acesso", "this account's sign-in has no access code"},
	{"o login dessa conta não está no arquivo do Rclone", "this account's sign-in is not in the Rclone file"},
	{"o login dessa conta não pôde ser copiado para o serviço", "this account's sign-in could not be copied to the service"},
	{"o login dessa conta não é do Google Drive", "this account's sign-in is not for Google Drive"},
	{"o login terminou, mas o Google recusou o acesso: ", "sign-in finished, but Google refused access: "},
	{"o modo serviço só funciona com o Rclone baixado pelo programa. Em Configurações, volte ao Rclone do programa", "service mode only works with the Rclone downloaded by the program. In Settings, go back to the program's Rclone"},
	{"o modo serviço só existe no Windows", "service mode only exists on Windows"},
	{"o pacote do Rclone veio sem o executável", "the Rclone package came without the executable"},
	{"o pedido do serviço veio com dado inválido", "the service request came with invalid data"},
	{"o serviço foi criado, mas o disco não apareceu: ", "the service was created, but the disk did not appear: "},
	{"o serviço foi criado, mas o disco não montou; o serviço foi removido", "the service was created, but the disk did not mount; the service was removed"},
	{"o serviço foi removido, mas o disco continua aparecendo; feche os programas que usam arquivos dele", "the service was removed, but the disk still shows; close the programs using its files"},
	{"o teste de montagem falhou, então o serviço não foi criado: ", "the mount test failed, so the service was not created: "},
	{"origem não permitida", "origin not allowed"},
	{"parâmetro desconhecido: ", "unknown parameter: "},
	{"parâmetro extra com caractere proibido", "extra parameter with a forbidden character"},
	{"pedido inválido", "invalid request"},
	{"cole o ID do cliente e a chave secreta", "paste the client ID and the client secret"},
	{"esse ID do cliente não tem o formato do Google; copie de novo pelo botão de copiar da página", "this client ID does not have Google's format; copy it again with the copy button on the page"},
	{"não consegui ler a chave da outra conta", "could not read the other account's key"},
	{"resposta do Rclone que não entendi: ", "Rclone response I did not understand: "},
	{"resposta inesperada ao procurar o instalador do WinFsp", "unexpected response while looking for the WinFsp installer"},
	{"sem conexão com a internet (ou o Google não respondeu).", "no internet connection (or Google did not respond)."},
	{"sem permissão para gravar nessa pasta", "no permission to write in this folder"},
	{"sessão inválida; feche e abra o programa de novo", "invalid session; close and open the program again"},
	{"tipo de parâmetro desconhecido", "unknown parameter type"},
	{"tipo de uso inválido", "invalid type of use"},
	{"valor com caractere proibido em ", "value with a forbidden character in "},
	{"valor solto nos parâmetros extras: ", "loose value in the extra parameters: "},
	{"<porta automática>", "<automatic port>"},
	// conta de serviço e somente leitura (0.12.0)
	{"escolha o arquivo JSON da conta de serviço", "choose the service account JSON file"},
	{"esse arquivo é grande demais para ser a chave de uma conta de serviço", "this file is too large to be a service account key"},
	{"esse arquivo não é um JSON válido", "this file is not valid JSON"},
	{"esse arquivo não é a chave de uma conta de serviço (o tipo dele não é service_account). No Google Cloud, baixe a chave em Contas de serviço › Chaves › Adicionar chave › JSON", "this file is not a service account key (its type is not service_account). In Google Cloud, download the key from Service accounts › Keys › Add key › JSON"},
	{"o arquivo não traz o e-mail da conta de serviço", "the file does not include the service account e-mail"},
	{"o arquivo aponta para um endereço que não é do Google", "the file points to an address that is not Google's"},
	{"o arquivo não traz a chave privada da conta de serviço", "the file does not include the service account private key"},
	{"a chave privada do arquivo não está num formato que o Google usa", "the file's private key is not in a format Google uses"},
	{"a chave da conta de serviço guardada está danificada", "the saved service account key is damaged"},
	{"a chave da conta de serviço aponta para um endereço que não é do Google", "the service account key points to an address that is not Google's"},
	{"não consegui assinar o pedido da conta de serviço", "could not sign the service account request"},
	{"o Google recusou a conta de serviço: ", "Google refused the service account: "},
	{"Guardando a conta de serviço…", "Saving the service account…"},
	{"o Google não reconhece esta conta de serviço: o robô ou a chave dele foram apagados no Google Cloud. Crie uma chave nova (JSON) e conecte de novo.", "Google does not recognize this service account: the robot or its key was deleted in Google Cloud. Create a new key (JSON) and connect again."},
	{"esta conta foi conectada como somente leitura: ela não pode alterar nem apagar nada no drive.", "this account was connected as read-only: it cannot change or delete anything in the drive."},
	// exemplos de caminho nas caixinhas
	{"/mnt/disco/cache-barao", "/mnt/disk/baron-cache"},
	{`D:\CacheBarao`, `D:\BaronCache`},
	{`D:\Logs\barao-disco.txt`, `D:\Logs\baron-disk.txt`},
	{"/home/voce/barao-disco.txt", "/home/you/baron-disk.txt"},
}

func init() {
	sort.SliceStable(trTrechos, func(i, j int) bool { return len(trTrechos[i][0]) > len(trTrechos[j][0]) })
}

// tr traduz para o idioma atual uma mensagem escrita em português.
func tr(s string) string {
	if s == "" || !ingles() {
		return s
	}
	for _, p := range trPadroes {
		s = p.re.ReplaceAllString(s, p.en)
	}
	for _, p := range trTrechos {
		if strings.Contains(s, p[0]) {
			s = strings.ReplaceAll(s, p[0], p[1])
		}
	}
	return s
}

// trNome traduz só nomes criados pelo próprio programa (nunca um nome
// escolhido pela pessoa).
func trNome(s string) string {
	if !ingles() {
		return s
	}
	switch s {
	case "Meu Drive":
		return "My Drive"
	case "Drive de equipe":
		return "Shared drive"
	case "Pasta do Drive":
		return "Drive folder"
	}
	if m := trPadroes[len(trPadroes)-1].re.FindStringSubmatch(s); m != nil {
		return "Google account " + m[1]
	}
	return s
}
