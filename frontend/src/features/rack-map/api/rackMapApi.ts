import { apiRequest } from '../../../lib/api-client';
import type {
  InventorySummary,
  LocationBatchesResponse,
  LocationRackSummary,
  StockLedgerEntry,
  UpdateBatchStatusRequest,
  UpdateBatchStatusResponse,
} from '../../../types/api';

export async function fetchLocations(zone?: string): Promise<LocationRackSummary[]> {
  const query = zone ? `?zone=${encodeURIComponent(zone)}` : '';
  const res = await apiRequest<LocationRackSummary[]>(`/locations${query}`);
  return res.data;
}

export async function fetchInventorySummary(): Promise<InventorySummary> {
  const res = await apiRequest<InventorySummary>('/inventory/summary');
  return res.data;
}

export async function fetchLocationBatches(locationId: string): Promise<LocationBatchesResponse> {
  const res = await apiRequest<LocationBatchesResponse>(
    `/locations/${encodeURIComponent(locationId)}/batches`,
  );
  return res.data;
}

export async function fetchLocationLedger(locationId: string): Promise<StockLedgerEntry[]> {
  const res = await apiRequest<StockLedgerEntry[]>(
    `/ledger?location_id=${encodeURIComponent(locationId)}&page=1&limit=10`,
  );
  return res.data;
}

export async function updateBatchStatus(
  batchId: string,
  payload: UpdateBatchStatusRequest,
): Promise<UpdateBatchStatusResponse> {
  const res = await apiRequest<UpdateBatchStatusResponse>(
    `/inventory/batches/${encodeURIComponent(batchId)}/status`,
    {
      method: 'PATCH',
      body: JSON.stringify(payload),
    },
  );
  return res.data;
}
