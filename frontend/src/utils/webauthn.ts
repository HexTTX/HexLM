export interface ServerCredentialDescriptor {
  type: 'public-key';
  id: string;
  transports?: AuthenticatorTransport[];
}

export interface ServerPasskeyCreationOptions {
  challenge: string;
  rp: { id?: string; name: string };
  user: { id: string; name: string; displayName: string };
  pubKeyCredParams: PublicKeyCredentialParameters[];
  timeout?: number;
  attestation?: AttestationConveyancePreference;
  authenticatorSelection?: AuthenticatorSelectionCriteria;
  excludeCredentials?: ServerCredentialDescriptor[];
}

export interface ServerPasskeyRequestOptions {
  challenge: string;
  rpId?: string;
  timeout?: number;
  userVerification?: UserVerificationRequirement;
  allowCredentials?: ServerCredentialDescriptor[];
}

export interface PasskeyRegistrationResult {
  client_data_json: string;
  attestation_object: string;
  transports: string[];
}

export interface PasskeyAssertionResult {
  credential_id: string;
  client_data_json: string;
  authenticator_data: string;
  signature: string;
}

export function isPasskeySupported(): boolean {
  return (
    typeof window !== 'undefined' &&
    typeof window.PublicKeyCredential !== 'undefined' &&
    typeof navigator !== 'undefined' &&
    typeof navigator.credentials !== 'undefined' &&
    window.isSecureContext
  );
}

export function base64UrlToBuffer(value: string): ArrayBuffer {
  const padded = value.replace(/-/g, '+').replace(/_/g, '/').padEnd(Math.ceil(value.length / 4) * 4, '=');
  const binary = atob(padded);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) {
    bytes[i] = binary.charCodeAt(i);
  }
  return bytes.buffer;
}

export function bufferToBase64Url(buffer: ArrayBuffer | Uint8Array): string {
  const bytes = buffer instanceof Uint8Array ? buffer : new Uint8Array(buffer);
  let binary = '';
  for (let i = 0; i < bytes.length; i++) {
    binary += String.fromCharCode(bytes[i] ?? 0);
  }
  return btoa(binary).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/g, '');
}

export async function createPasskeyCredential(
  options: ServerPasskeyCreationOptions,
): Promise<PasskeyRegistrationResult> {
  if (!isPasskeySupported()) {
    throw new Error('当前浏览器或非 HTTPS 环境不支持通行密钥');
  }
  const publicKey: PublicKeyCredentialCreationOptions = {
    challenge: base64UrlToBuffer(options.challenge),
    rp: options.rp,
    user: {
      id: base64UrlToBuffer(options.user.id),
      name: options.user.name,
      displayName: options.user.displayName,
    },
    pubKeyCredParams: options.pubKeyCredParams,
    timeout: options.timeout ?? 60000,
    attestation: options.attestation ?? 'none',
    authenticatorSelection: options.authenticatorSelection,
    excludeCredentials: (options.excludeCredentials ?? []).map((item) => ({
      type: item.type,
      id: base64UrlToBuffer(item.id),
      transports: item.transports,
    })),
  };

  const credential = (await navigator.credentials.create({ publicKey })) as PublicKeyCredential | null;
  if (!credential) {
    throw new Error('未获取到通行密钥凭证');
  }
  const response = credential.response as AuthenticatorAttestationResponse;
  const transports = typeof response.getTransports === 'function' ? response.getTransports() : [];
  return {
    client_data_json: bufferToBase64Url(response.clientDataJSON),
    attestation_object: bufferToBase64Url(response.attestationObject),
    transports,
  };
}

export async function getPasskeyAssertion(
  options: ServerPasskeyRequestOptions,
): Promise<PasskeyAssertionResult> {
  if (!isPasskeySupported()) {
    throw new Error('当前浏览器或非 HTTPS 环境不支持通行密钥');
  }
  const publicKey: PublicKeyCredentialRequestOptions = {
    challenge: base64UrlToBuffer(options.challenge),
    rpId: options.rpId,
    timeout: options.timeout ?? 60000,
    userVerification: options.userVerification ?? 'preferred',
    allowCredentials: options.allowCredentials?.map((item) => ({
      type: item.type,
      id: base64UrlToBuffer(item.id),
      transports: item.transports,
    })),
  };

  const credential = (await navigator.credentials.get({ publicKey })) as PublicKeyCredential | null;
  if (!credential) {
    throw new Error('未获取到通行密钥验证结果');
  }
  const response = credential.response as AuthenticatorAssertionResponse;
  return {
    credential_id: bufferToBase64Url(credential.rawId),
    client_data_json: bufferToBase64Url(response.clientDataJSON),
    authenticator_data: bufferToBase64Url(response.authenticatorData),
    signature: bufferToBase64Url(response.signature),
  };
}

export function formatPasskeyError(error: unknown, fallback: string): string {
  if (error instanceof DOMException) {
    switch (error.name) {
      case 'NotAllowedError':
      case 'AbortError':
        return '已取消通行密钥验证或操作超时';
      case 'InvalidStateError':
        return '该设备上的通行密钥已绑定，无需重复添加';
      case 'SecurityError':
        return '通行密钥需要在 HTTPS 或 localhost 安全上下文中使用';
      case 'NotSupportedError':
        return '当前设备或浏览器不支持此通行密钥算法';
    }
  }
  if (error instanceof Error && error.message) {
    return error.message;
  }
  return fallback;
}
