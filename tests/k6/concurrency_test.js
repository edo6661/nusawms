import http from 'k6/http';
import { check } from 'k6';
import { Counter } from 'k6/metrics';

const BASE_URL = __ENV.BASE_URL || 'http://host.docker.internal:8080/api/v1';

const outboundCreated = new Counter('outbound_created');
const outboundInsufficient = new Counter('outbound_insufficient_stock');
const putawayCreated = new Counter('putaway_created');
const putawayCapacityExceeded = new Counter('putaway_capacity_exceeded');
const unexpectedServerErrors = new Counter('unexpected_server_errors');

export const options = {
  scenarios: {
    concurrent_fefo_outbound: {
      executor: 'shared-iterations',
      exec: 'outboundAllocation',
      vus: 25,
      iterations: 60,
      maxDuration: '30s',
    },
    concurrent_capacity_putaway: {
      executor: 'shared-iterations',
      exec: 'capacityPutaway',
      vus: 15,
      iterations: 30,
      maxDuration: '30s',
    },
  },
  thresholds: {
    unexpected_server_errors: ['count==0'],
    checks: ['rate==1.0'],
  },
};

export function setup() {
  const prodRes = http.get(`${BASE_URL}/products`);
  check(prodRes, { 'products loaded': (r) => r.status === 200 });
  const products = prodRes.json('data') || [];

  const locRes = http.get(`${BASE_URL}/locations`);
  check(locRes, { 'locations loaded': (r) => r.status === 200 });
  const locations = locRes.json('data') || [];

  const outboundProduct = products.find((p) => p.sku === 'SKU-FNB-001') || products[0];
  const putawayProduct = products.find((p) => p.sku === 'SKU-IND-001') || products[0];
  const targetLocation =
    locations.find((l) => l.location_type === 'STORAGE' && l.available_capacity > 0) ||
    locations[0];

  if (!outboundProduct || !putawayProduct || !targetLocation) {
    throw new Error('Seeded products or locations not found');
  }

  return {
    outboundProductId: outboundProduct.id,
    initialAvailable: outboundProduct.total_available ?? 0,
    putawayProductId: putawayProduct.id,
    targetLocationId: targetLocation.id,
    targetLocationMaxCap: targetLocation.max_capacity,
  };
}

export function outboundAllocation(data) {
  const payload = JSON.stringify({
    items: [
      {
        product_id: data.outboundProductId,
        qty_requested: 5,
      },
    ],
  });

  const res = http.post(`${BASE_URL}/outbound/orders`, payload, {
    headers: { 'Content-Type': 'application/json' },
    responseCallback: http.expectedStatuses(201, 409),
  });

  if (res.status === 201) {
    outboundCreated.add(1);
  } else if (res.status === 409) {
    outboundInsufficient.add(1);
  } else {
    unexpectedServerErrors.add(1);
  }

  check(res, {
    'outbound status is 201 or 409 (no 500/deadlock)': (r) =>
      r.status === 201 || r.status === 409,
    'outbound 409 has INSUFFICIENT_STOCK code': (r) =>
      r.status !== 409 || r.json('error.code') === 'INSUFFICIENT_STOCK',
  });
}

export function capacityPutaway(data) {
  const payload = JSON.stringify({
    location_id: data.targetLocationId,
    product_id: data.putawayProductId,
    batch_no: 'LOT-K6-LOAD',
    qty: 1,
    reference_id: `K6-RCV-${__VU}-${__ITER}`,
  });

  const res = http.post(`${BASE_URL}/inventory/receive-putaway`, payload, {
    headers: { 'Content-Type': 'application/json' },
    responseCallback: http.expectedStatuses(201, 409),
  });

  if (res.status === 201) {
    putawayCreated.add(1);
  } else if (res.status === 409) {
    putawayCapacityExceeded.add(1);
  } else {
    unexpectedServerErrors.add(1);
  }

  check(res, {
    'putaway status is 201 or 409 (no 500/deadlock)': (r) =>
      r.status === 201 || r.status === 409,
    'putaway 409 has LOCATION_CAPACITY_EXCEEDED code': (r) =>
      r.status !== 409 || r.json('error.code') === 'LOCATION_CAPACITY_EXCEEDED',
  });
}

export function teardown(data) {
  const locRes = http.get(`${BASE_URL}/locations`);
  const locations = locRes.json('data') || [];
  const loc = locations.find((l) => l.id === data.targetLocationId);

  check(loc, {
    'zero over-capacity on target location': (l) =>
      l && l.current_occupancy <= data.targetLocationMaxCap,
  });
}
