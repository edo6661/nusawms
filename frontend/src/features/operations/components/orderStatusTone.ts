import type { BadgeTone } from '../../../components/ui/Badge';
import type { OutboundOrderStatus } from '../../../types/api';

export const orderStatusToneMap: Record<OutboundOrderStatus, BadgeTone> = {
  PENDING: 'neutral',
  ALLOCATED: 'warning',
  PICKED: 'hold',
  DISPATCHED: 'normal',
  CANCELLED: 'critical',
};
