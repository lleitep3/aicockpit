# Copy — ditado com Amazon Transcribe Streaming

Português brasileiro (pt-BR), região São Paulo (sa-east-1), exclusivamente conta DEV. API local em POST /api/v1/transcription emite URL WebSocket SigV4 válida por 60 segundos. AWS CLI v2 resolve perfil local; STS verifica a conta com as mesmas credenciais da assinatura. A chave secreta não sai do servidor. URL assinada é um bearer temporário, não registrar nem persistir. O navegador transmite PCM de 16 kHz diretamente à AWS por TLS, sem bucket ou arquivo de áudio local. O texto fica editável no composer antes do envio ao Copy.

## Configuração

COCKPIT_TRANSCRIBE_AWS_PROFILE: perfil explícito, padrão default. COCKPIT_TRANSCRIBE_DEV_ACCOUNT_ID: ID de DEV previamente confirmado, obrigatório; sem ele o recurso falha fechado. Nomes de perfil contendo prod e divergência de conta são recusados. Credenciais e endpoints AWS do ambiente são descartados. Permissão IAM mínima, preferencialmente role dedicada e temporária:

```json
{"Version":"2012-10-17","Statement":[{"Effect":"Allow","Action":"transcribe:StartStreamTranscriptionWebSocket","Resource":"*","Condition":{"StringEquals":{"aws:RequestedRegion":"sa-east-1"}}}]}
```

Não houve alteração na infraestrutura AWS. Cobrança por uso; limite de três minutos no cliente não é limite IAM para clientes modificados. A AWS recebe o áudio; não transferir dados de pacientes ou dados sensíveis sem política e autorização correspondentes. Verificar política de uso e retenção de dados da AWS.

## Validação

Conferir perfil DEV via STS, autenticação e permissão IAM. Iniciar Cockpit com as variáveis acima. Permitir microfone em http://127.0.0.1:8090; gravar/parar, revisar texto e enviar manualmente. Validar cancelamento, falha de microfone, conta divergente, perda de rede e credencial expirada. Executar testes Go 1.26+, Node e gates do repositório. Referências: https://docs.aws.amazon.com/transcribe/latest/dg/streaming-setting-up.html e https://docs.aws.amazon.com/general/latest/gr/transcribe.html .

## Experiência e limites

O microfone substitui o reconhecimento de voz do navegador apenas no Copy. Gravação explícita, prévia parcial, finalização ou descarte; no fim o texto confirmado é anexado ao rascunho e o usuário decide enviar. Trocar de sessão, recolher painel ou sair da página cancela a captura. AudioWorklet coleta PCM mono a 16 kHz em frames de 100 ms. A interface evita envio durante o ditado e encerra as tracks no cancelamento/finalização. Sem armazenamento de gravações pelo Cockpit e sem log de URL assinada. Testes de protocolo, ciclo de vida simulado e falhas de conta foram incluídos. O teste ponta a ponta com AWS real e a validação na máquina local continuam necessários; o repositório exige Go 1.26+, que não está disponível neste ambiente de edição remota.
