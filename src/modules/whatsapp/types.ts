export type IncomingContent =
  | { kind: 'text'; text: string }
  | { kind: 'caption'; text: string }
  | { kind: 'unsupported' }
  | { kind: 'reaction' };

export interface IncomingMessage {
  id: string;
  phone: string;
  providerAt: Date;
  receivedAt: Date;
  content: IncomingContent;
}

export interface DeliveryUpdate {
  id: string;
  status: 'sent' | 'delivered' | 'read' | 'failed';
  at: Date;
}

export interface MessageSender {
  send(phone: string, text: string): Promise<string>;
}

export class SendFailure extends Error {
  constructor(
    public readonly category: 'transient' | 'permanent' | 'ambiguous',
    public readonly reason: string,
  ) {
    super(reason);
  }
}
