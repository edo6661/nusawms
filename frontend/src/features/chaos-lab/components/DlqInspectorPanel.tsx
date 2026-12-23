import { useState } from 'react';
import { Eye, RefreshCw, RotateCcw, Skull, Timer } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { formatDateTimeWIB } from '../../../lib/date-wib';
import { formatApiError } from '../../../lib/error-i18n';
import { useUrlSearchParams } from '../../../lib/use-url-params';
import type { DeadLetterEvent, DeadLetterEventStatus } from '../../../types/api';
import { Badge, type BadgeTone } from '../../../components/ui/Badge';
import { Button } from '../../../components/ui/Button';
import { Card } from '../../../components/ui/Card';
import { DataTable, type DataTableColumn } from '../../../components/ui/DataTable';
import { Dialog } from '../../../components/ui/Dialog';
import { IconButton } from '../../../components/ui/IconButton';
import { InlineAlert } from '../../../components/ui/InlineAlert';
import { Select } from '../../../components/ui/Select';
import { useToast } from '../../../components/ui/useToast';
import { Tooltip } from '../../../components/ui/Tooltip';
import {
  useDlqEvents,
  useReplayDlqEvent,
  useTriggerPoisonPill,
} from '../hooks/useChaosLab';
import { useCooldownTimer } from '../hooks/useCooldownTimer';

const dlqStatusTone: Record<DeadLetterEventStatus, BadgeTone> = {
  PENDING_REPLAY: 'warning',
  REPLAYED: 'normal',
  DISCARDED: 'neutral',
};

const VALID_DLQ_STATUSES: DeadLetterEventStatus[] = ['PENDING_REPLAY', 'REPLAYED', 'DISCARDED'];

function parseDlqStatus(raw: string | null): DeadLetterEventStatus | '' {
  if (raw && VALID_DLQ_STATUSES.includes(raw as DeadLetterEventStatus)) {
    return raw as DeadLetterEventStatus;
  }
  return '';
}

export function DlqInspectorPanel() {
  const { t, i18n } = useTranslation();
  const { pushToast } = useToast();
  const cooldown = useCooldownTimer();
  const [params, updateParams] = useUrlSearchParams();

  const statusFilter = parseDlqStatus(params.get('dlqStatus'));
  const page = Math.max(1, Number(params.get('dlqPage') ?? '1') || 1);

  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [previewEvent, setPreviewEvent] = useState<DeadLetterEvent | null>(null);
  const [replayingId, setReplayingId] = useState<string | null>(null);

  const dlqQuery = useDlqEvents({ status: statusFilter, page, limit: 10 });
  const poisonMutation = useTriggerPoisonPill();
  const replayMutation = useReplayDlqEvent();

  const locale = i18n.language === 'id' ? 'id-ID' : 'en-GB';

  const handlePoisonPill = async () => {
    setErrorMsg(null);
    try {
      const res = await poisonMutation.mutateAsync();
      cooldown.start(10);
      // reset restrictive status filter so the newly queued event is immediately visible
      if (statusFilter !== '' && statusFilter !== 'PENDING_REPLAY') {
        updateParams({ dlqStatus: null, dlqPage: '1' });
      }
      pushToast('success', t('chaosLab.dlq.poisonQueued', { id: res.event_id.slice(0, 8) }));
    } catch (err) {
      cooldown.syncFromError(err);
      setErrorMsg(formatApiError(err, t));
    }
  };

  const handleReplay = async (row: DeadLetterEvent) => {
    setErrorMsg(null);
    setReplayingId(row.id);
    try {
      await replayMutation.mutateAsync(row.id);
      pushToast('success', t('chaosLab.dlq.replaySuccess', { id: row.original_event_id.slice(0, 8) }));
    } catch (err) {
      setErrorMsg(formatApiError(err, t));
    } finally {
      setReplayingId(null);
    }
  };

  const columns: DataTableColumn<DeadLetterEvent>[] = [
    {
      key: 'failed_at',
      header: t('chaosLab.dlq.colFailedAt'),
      render: (row) => (
        <span className="font-mono tabular-nums whitespace-nowrap text-[var(--text-secondary)]">
          {formatDateTimeWIB(row.failed_at, locale)}
        </span>
      ),
    },
    {
      key: 'routing_key',
      header: t('chaosLab.dlq.colRoutingKey'),
      render: (row) => (
        <div className="space-y-0.5">
          <p className="font-mono font-medium text-[var(--text-primary)]">{row.routing_key}</p>
          <p className="font-mono text-[10px] text-[var(--text-muted)]">
            {row.original_event_id.slice(0, 8)}
          </p>
        </div>
      ),
    },
    {
      key: 'status',
      header: t('chaosLab.dlq.colStatus'),
      render: (row) => (
        <Badge tone={dlqStatusTone[row.status]}>
          {t(`chaosLab.dlq.statuses.${row.status}`)}
        </Badge>
      ),
    },
    {
      key: 'error_reason',
      header: t('chaosLab.dlq.colErrorReason'),
      render: (row) => (
        <span className="text-[var(--text-secondary)] line-clamp-2 max-w-xs">
          {row.error_reason}
        </span>
      ),
    },
    {
      key: 'actions',
      header: t('chaosLab.dlq.colActions'),
      align: 'right',
      render: (row) => (
        <div className="inline-flex items-center justify-end gap-1.5">
          <Tooltip content={t('chaosLab.dlq.previewPayload')}>
            <IconButton
              showNativeTitle={false}
              label={t('chaosLab.dlq.previewPayload')}
              onClick={() => setPreviewEvent(row)}
            >
              <Eye className="h-3.5 w-3.5" aria-hidden="true" />
            </IconButton>
          </Tooltip>
          <Button
            size="sm"
            variant={row.status === 'PENDING_REPLAY' ? 'primary' : 'secondary'}
            disabled={row.status !== 'PENDING_REPLAY' || replayingId === row.id}
            loading={replayingId === row.id}
            onClick={() => handleReplay(row)}
          >
            <RotateCcw className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
            {t('chaosLab.dlq.replayCta')}
          </Button>
        </div>
      ),
    },
  ];

  return (
    <Card className="p-4 sm:p-5 space-y-4">
      <div className="flex flex-col sm:flex-row sm:items-start sm:justify-between gap-3">
        <div className="space-y-1">
          <h2 className="text-sm font-semibold text-[var(--text-primary)]">
            {t('chaosLab.dlq.title')}
          </h2>
          <p className="text-xs text-[var(--text-secondary)] max-w-2xl">
            {t('chaosLab.dlq.description')}
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2 shrink-0">
          <Select
            aria-label={t('chaosLab.dlq.filterStatus')}
            value={statusFilter}
            onChange={(e) =>
              updateParams({
                dlqStatus: (e.target.value as DeadLetterEventStatus | '') || null,
                dlqPage: '1',
              })
            }
            className="w-44"
          >
            <option value="">{t('chaosLab.dlq.allStatuses')}</option>
            <option value="PENDING_REPLAY">{t('chaosLab.dlq.statuses.PENDING_REPLAY')}</option>
            <option value="REPLAYED">{t('chaosLab.dlq.statuses.REPLAYED')}</option>
            <option value="DISCARDED">{t('chaosLab.dlq.statuses.DISCARDED')}</option>
          </Select>

          {statusFilter ? (
            <Button
              size="sm"
              variant="ghost"
              onClick={() => updateParams({ dlqStatus: null, dlqPage: '1' })}
            >
              <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
              {t('common.clearFilters')}
            </Button>
          ) : null}

          {cooldown.secondsLeft > 0 ? (
            <Badge tone="warning" className="tabular-nums">
              <Timer className="h-3.5 w-3.5" aria-hidden="true" />
              {t('chaosLab.cooldownBadge', { seconds: cooldown.secondsLeft })}
            </Badge>
          ) : null}

          <Button
            variant="danger"
            size="md"
            loading={poisonMutation.isPending}
            disabled={poisonMutation.isPending || cooldown.secondsLeft > 0}
            onClick={handlePoisonPill}
          >
            <Skull className="h-4 w-4 shrink-0" aria-hidden="true" />
            {cooldown.secondsLeft > 0
              ? t('chaosLab.dlq.poisonCooldown', { seconds: cooldown.secondsLeft })
              : t('chaosLab.dlq.poisonCta')}
          </Button>
        </div>
      </div>

      {errorMsg ? <InlineAlert tone="error" message={errorMsg} /> : null}

      {dlqQuery.isError ? (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-[var(--status-critical)]/30 bg-[var(--status-critical-bg)] px-3.5 py-2.5">
          <InlineAlert
            tone="error"
            message={formatApiError(dlqQuery.error, t)}
            className="border-0 bg-transparent p-0"
          />
          <Button size="sm" variant="secondary" onClick={() => void dlqQuery.refetch()}>
            <RefreshCw className="h-3.5 w-3.5" aria-hidden="true" />
            {t('common.retry')}
          </Button>
        </div>
      ) : null}

      <DataTable
        columns={columns}
        rows={dlqQuery.data?.data ?? []}
        rowKey={(row) => row.id}
        loading={dlqQuery.isLoading}
        emptyMessage={t('chaosLab.dlq.empty')}
        emptyAction={
          statusFilter ? (
            <Button
              size="sm"
              variant="secondary"
              onClick={() => updateParams({ dlqStatus: null, dlqPage: '1' })}
            >
              <RotateCcw className="h-3.5 w-3.5" aria-hidden="true" />
              {t('common.clearFilters')}
            </Button>
          ) : undefined
        }
        meta={dlqQuery.data?.meta}
        onPageChange={(nextPage) => updateParams({ dlqPage: String(nextPage) })}
        pageLabel={(p, tp, total) => t('common.pageInfo', { page: p, totalPages: tp, total })}
        prevLabel={t('common.prev')}
        nextLabel={t('common.next')}
      />

      <Dialog
        open={Boolean(previewEvent)}
        onClose={() => setPreviewEvent(null)}
        title={t('chaosLab.dlq.payloadModalTitle')}
        subtitle={previewEvent ? `${previewEvent.routing_key} · ${previewEvent.id}` : undefined}
        closeLabel={t('common.close')}
      >
        {previewEvent ? (
          <div className="space-y-3">
            <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-[var(--text-secondary)]">
              <Badge tone={dlqStatusTone[previewEvent.status]}>
                {t(`chaosLab.dlq.statuses.${previewEvent.status}`)}
              </Badge>
              <span className="font-mono tabular-nums">
                {formatDateTimeWIB(previewEvent.failed_at, locale)}
              </span>
            </div>
            <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)] p-3">
              <p className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-secondary)] mb-1">
                {t('chaosLab.dlq.colErrorReason')}
              </p>
              <p className="text-xs text-[var(--text-primary)]">{previewEvent.error_reason}</p>
            </div>
            <div className="rounded-lg border border-[var(--border-subtle)] bg-[var(--bg-surface-elevated)] p-3 overflow-x-auto">
              <p className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-secondary)] mb-1.5">
                {t('chaosLab.dlq.jsonPayloadHeading')}
              </p>
              <pre className="text-[11px] font-mono text-[var(--text-primary)] whitespace-pre-wrap break-all">
                {JSON.stringify(previewEvent.payload, null, 2)}
              </pre>
            </div>
          </div>
        ) : null}
      </Dialog>
    </Card>
  );
}
