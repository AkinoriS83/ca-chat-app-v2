// 画面の文言(英語)。

import type { Texts } from './types';

const unavailable = 'The operation could not be completed. Please try again';

export const en: Texts = {
  title: 'Chat',
  languageChoice: 'Display language',
  loading: 'Loading',
  tryAgain: 'Try again',
  connection: {
    lost: 'The connection to the server was lost. Trying to reconnect',
    restored: 'The connection to the server was restored',
  },
  login: {
    heading: 'Log in',
    contact: 'Email address',
    secret: 'Password',
    submit: 'Log in',
    toRequest: 'If you do not have an account, request registration.',
    toRequestButton: 'Go to registration',
    toReset: 'If you forgot your password, request a password reset.',
    toResetButton: 'Go to password reset',
  },
  request: {
    heading: 'Registration request',
    contact: 'Email address',
    submit: 'Request registration',
    accepted:
      'We have sent you instructions. Open the link in them to continue your registration. If they do not arrive, request registration again',
    toLogin: 'Go to login',
  },
  registration: {
    heading: 'Registration',
    handle: 'Username',
    displayName: 'Display name',
    secret: 'Password',
    submit: 'Register',
    completed: 'Your registration is complete. Please log in',
    invalid: 'This link cannot be used. Request registration again. If you have already registered, you can log in',
    toLogin: 'Go to login',
  },
  resetRequest: {
    heading: 'Password reset request',
    contact: 'Email address',
    submit: 'Request a password reset',
    accepted:
      'We have sent you instructions. Open the link in them to set a new password. If they do not arrive, request a password reset again',
    toLogin: 'Go to login',
  },
  reset: {
    heading: 'Password reset',
    secret: 'New password',
    submit: 'Reset password',
    completed: 'Your password has been reset. Please log in with your new password',
    invalid:
      'This link cannot be used. Request a password reset again. If you have already reset your password, you can log in with your new password',
    secretInvalid:
      'Enter a password of 10 to 128 characters, using English letters, digits, and symbols. You cannot reuse your previous password',
    toLogin: 'Go to login',
  },
  formError: {
    contact_invalid: 'The format of the email address is not valid',
    rate_limited: 'You have reached the limit on the number of attempts. Wait a while, then try again',
    input_invalid: 'Some of the fields are not valid',
    handle_taken: 'This username is already in use. Enter a different username',
    login_failed: 'The email address or the password is incorrect',
    partner_not_found: 'User not found',
    partner_is_self: 'You cannot choose yourself',
    unavailable,
  },
  fieldError: {
    handle: 'Enter a username of 3 to 20 characters, using lowercase English letters, digits, and "_"',
    displayName:
      'Enter a display name of 1 to 30 characters. It cannot contain line breaks or other characters that are not allowed',
    secret: 'Enter a password of 10 to 128 characters, using English letters, digits, and symbols',
  },
  me: {
    heading: 'Logged-in user',
    logout: 'Log out',
  },
  secretChange: {
    open: 'Change password',
    heading: 'Change password',
    currentSecret: 'Current password',
    newSecret: 'New password',
    submit: 'Change',
    close: 'Close',
    changed: 'Your password has been changed. Your other devices have been logged out',
    newSecretInvalid:
      'Enter a password of 10 to 128 characters, using English letters, digits, and symbols. It must be different from your current password',
    mismatch: 'The current password is incorrect',
  },
  contactChange: {
    open: 'Change email address',
    heading: 'Change email address',
    currentSecret: 'Current password',
    newContact: 'New email address',
    submit: 'Send instructions',
    close: 'Close',
    requested:
      'We have sent instructions to your new email address. Open the link in them while logged in to complete the change. If they do not arrive, try again',
    unchanged: 'This is the same as your current email address. Enter a different one',
  },
  profileEdit: {
    open: 'Edit profile',
    heading: 'Edit profile',
    submit: 'Save',
    close: 'Close',
    saved: 'Your profile has been saved',
  },
  contactConfirm: {
    heading: 'Confirm email address change',
    description:
      'The email address of the account you are logged in to will be replaced with the one that received these instructions',
    submit: 'Replace',
    completed:
      'Your email address has been changed. From now on, use your new email address to log in and to reset your password',
    invalid:
      'This link cannot be used. Try changing your email address again. If you have already completed the change, you can log in with your new email address',
    toChat: 'Go to chat',
  },
  partner: {
    heading: 'Find a user',
    handle: 'Username of the other user',
    submit: 'Open conversation',
  },
  conversations: {
    heading: 'Conversations',
    empty: 'No conversations yet. Find a user to start one',
    failed: 'The conversations could not be loaded',
    more: 'Show more',
    moreFailed: 'More conversations could not be loaded. Please try again',
  },
  presence: {
    online: 'Online',
    offline: 'Offline',
  },
  conversation: {
    heading: (displayName) => `Conversation with ${displayName}`,
    historyFailed: 'The history could not be loaded. Open the conversation again',
    empty: 'No messages yet',
    older: 'Show older messages',
    olderFailed: 'Older messages could not be loaded. Please try again',
    noOlder: 'There are no older messages',
    messages: 'Messages',
    sending: 'Sending',
    sendFailed: 'The message could not be sent',
    sendRejected: (reason) => `The message could not be sent: ${reason}`,
    reject: {
      body_too_long: 'The message exceeds the maximum length (4,000 characters)',
      body_empty: 'The message is empty',
      body_invalid_char: 'The message contains characters that are not allowed',
      rate_limited: 'You have reached the limit on sending messages. Wait a while, then send it again',
      other: 'The message was rejected',
    },
    retry: 'Send again',
    dismiss: 'Remove',
  },
  composer: {
    label: 'Compose',
    body: 'Message',
    submit: 'Send',
  },
};
