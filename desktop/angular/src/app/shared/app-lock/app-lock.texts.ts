import { AppLockError } from 'src/app/services';

/**
 * Texts of the app lock.
 *
 * Unlike the rest of the user interface, these are translated, as the lock screen
 * is what people see that the app lock is made for. It needs to be easy to
 * understand and must not alarm anyone.
 */
const en = {
  // Lock screen
  lockedTitle: 'Portmaster is locked',
  lockedMessage: 'You do not need to do anything here. You can simply close this window.',
  closeWindow: 'Close window',
  unlockLabel: 'Only the person who takes care of this computer needs the password:',
  unlock: 'Unlock',

  // Menu
  menuTooltip: 'Password Protection',
  setPassword: 'Set Password',
  lockNow: 'Lock Now',
  changePassword: 'Change Password',
  removePassword: 'Remove Password',

  // Dialog
  setMessage: 'With a password, nobody can change settings, pause or shut down Portmaster by accident. '
    + 'It locks itself when you close this window or do not use it for 5 minutes.',
  removeMessage: 'Without a password, everyone who uses this computer can change settings, pause and shut down Portmaster.',
  recoveryHint: 'Keep the password in a safe place. If it is lost, an administrator of this computer must delete '
    + 'the file "app-lock.json" in the Portmaster data directory and restart the computer.',
  currentPassword: 'Current password',
  newPassword: 'New password',
  repeatPassword: 'Repeat new password',
  tooShort: 'Use at least 4 characters.',
  mismatch: 'The passwords do not match.',
  cancel: 'Cancel',
  passwordSet: 'Password Protection Enabled',
  passwordChanged: 'Password Changed',
  passwordRemoved: 'Password Protection Disabled',
  lockFailed: 'Failed to Lock',

  errors: {
    'wrong-password': 'Wrong password.',
    'too-many-attempts': 'Too many attempts. Please wait 30 seconds.',
    'invalid-password': 'This password cannot be used. Use 4 to 256 characters.',
    'unavailable': 'Portmaster is not responding. Please try again.',
    'unknown': 'This did not work. If the password file is damaged, an administrator of this computer must delete '
      + 'the file "app-lock.json" in the Portmaster data directory and restart the computer.',
  } as { [key in AppLockError]: string },
};

const pt: typeof en = {
  // Lock screen
  lockedTitle: 'O Portmaster está bloqueado',
  lockedMessage: 'Você não precisa fazer nada aqui. Pode simplesmente fechar esta janela.',
  closeWindow: 'Fechar janela',
  unlockLabel: 'Só quem cuida deste computador precisa da senha:',
  unlock: 'Desbloquear',

  // Menu
  menuTooltip: 'Proteção por senha',
  setPassword: 'Definir senha',
  lockNow: 'Bloquear agora',
  changePassword: 'Alterar senha',
  removePassword: 'Remover senha',

  // Dialog
  setMessage: 'Com uma senha, ninguém altera configurações, pausa ou desliga o Portmaster sem querer. '
    + 'Ele se bloqueia sozinho quando você fecha esta janela ou fica 5 minutos sem usá-la.',
  removeMessage: 'Sem a senha, qualquer pessoa que use este computador pode alterar configurações, pausar e desligar o Portmaster.',
  recoveryHint: 'Guarde a senha em um lugar seguro. Se ela for perdida, um administrador deste computador precisa apagar '
    + 'o arquivo "app-lock.json" na pasta de dados do Portmaster e reiniciar o computador.',
  currentPassword: 'Senha atual',
  newPassword: 'Nova senha',
  repeatPassword: 'Repita a nova senha',
  tooShort: 'Use pelo menos 4 caracteres.',
  mismatch: 'As senhas não são iguais.',
  cancel: 'Cancelar',
  passwordSet: 'Proteção por senha ativada',
  passwordChanged: 'Senha alterada',
  passwordRemoved: 'Proteção por senha desativada',
  lockFailed: 'Não foi possível bloquear',

  errors: {
    'wrong-password': 'Senha incorreta.',
    'too-many-attempts': 'Muitas tentativas. Aguarde 30 segundos.',
    'invalid-password': 'Esta senha não pode ser usada. Use de 4 a 256 caracteres.',
    'unavailable': 'O Portmaster não está respondendo. Tente novamente.',
    'unknown': 'Não funcionou. Se o arquivo da senha estiver danificado, um administrador deste computador precisa apagar '
      + 'o arquivo "app-lock.json" na pasta de dados do Portmaster e reiniciar o computador.',
  },
};

/** The texts of the app lock in the language of the system. */
export const appLockTexts = navigator.language.toLowerCase().startsWith('pt') ? pt : en;
