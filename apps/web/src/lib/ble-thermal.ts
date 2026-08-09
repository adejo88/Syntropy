/**
 * Web Bluetooth ESC/POS thermal print helpers (58mm / 80mm class printers).
 * Uses common BLE UART service UUIDs (e.g. Printers with 0x18F0).
 */

const ESC = 0x1b;
const GS = 0x1d;

function textEncoder(s: string): Uint8Array {
  return new TextEncoder().encode(s);
}

function concat(...parts: Uint8Array[]): Uint8Array {
  const len = parts.reduce((a, p) => a + p.length, 0);
  const out = new Uint8Array(len);
  let o = 0;
  for (const p of parts) {
    out.set(p, o);
    o += p.length;
  }
  return out;
}

/** Build a simple ESC/POS receipt payload for voucher codes. */
export function buildVoucherEscPos(opts: {
  title?: string;
  packageName?: string;
  codes: string[];
  footer?: string;
}): Uint8Array {
  const init = new Uint8Array([ESC, 0x40]); // ESC @
  const center = new Uint8Array([ESC, 0x61, 1]);
  const left = new Uint8Array([ESC, 0x61, 0]);
  const boldOn = new Uint8Array([ESC, 0x45, 1]);
  const boldOff = new Uint8Array([ESC, 0x45, 0]);
  const cut = new Uint8Array([GS, 0x56, 0]); // full cut if supported
  const nl = textEncoder("\n");

  const chunks: Uint8Array[] = [init, center, boldOn];
  chunks.push(textEncoder(opts.title ?? "Syntropy Voucher"));
  chunks.push(nl, boldOff);
  if (opts.packageName) {
    chunks.push(textEncoder(opts.packageName), nl);
  }
  chunks.push(textEncoder("------------------------"), nl, left);

  for (const code of opts.codes) {
    chunks.push(boldOn, textEncoder(code), boldOff, nl);
    chunks.push(textEncoder("Scan / redeem at portal"), nl);
    chunks.push(textEncoder("------------------------"), nl);
  }

  if (opts.footer) {
    chunks.push(center, textEncoder(opts.footer), nl);
  }
  chunks.push(nl, nl, nl, cut);
  return concat(...chunks);
}

export type BlePrintResult = {
  deviceName: string;
  written: boolean;
  note?: string;
};

/**
 * Request a BLE printer and attempt to write ESC/POS bytes.
 * Falls back to device selection toast if GATT write is unavailable.
 */
export async function printThermalEscPos(
  payload: Uint8Array,
): Promise<BlePrintResult> {
  const nav = navigator as Navigator & {
    bluetooth?: {
      requestDevice: (opts: {
        acceptAllDevices?: boolean;
        filters?: Array<{ services?: string[]; namePrefix?: string }>;
        optionalServices?: string[];
      }) => Promise<BluetoothDeviceLike>;
    };
  };

  if (!nav.bluetooth) {
    throw new Error(
      "Web Bluetooth is not available. Use Chrome/Edge on HTTPS or localhost.",
    );
  }

  const device = await nav.bluetooth.requestDevice({
    acceptAllDevices: true,
    optionalServices: [
      "000018f0-0000-1000-8000-00805f9b34fb", // common printer service
      "0000ff00-0000-1000-8000-00805f9b34fb",
      "0000ae30-0000-1000-8000-00805f9b34fb",
    ],
  });

  const name = device.name || "Thermal printer";

  if (!device.gatt) {
    return {
      deviceName: name,
      written: false,
      note: "Device selected but GATT not available in this browser context.",
    };
  }

  const server = await device.gatt.connect();
  const services = await server.getPrimaryServices();
  for (const service of services) {
    const chars = await service.getCharacteristics();
    for (const ch of chars) {
      const props = ch.properties;
      if (props.write || props.writeWithoutResponse) {
        // Write in 180-byte chunks (typical MTU-safe size)
        const chunkSize = 180;
        for (let i = 0; i < payload.length; i += chunkSize) {
          const slice = payload.slice(i, i + chunkSize);
          if (props.writeWithoutResponse && ch.writeValueWithoutResponse) {
            await ch.writeValueWithoutResponse(slice);
          } else {
            await ch.writeValue(slice);
          }
        }
        return { deviceName: name, written: true };
      }
    }
  }

  return {
    deviceName: name,
    written: false,
    note: "Connected but no writable characteristic found. Printer may need a vendor profile.",
  };
}

type BluetoothDeviceLike = {
  name?: string;
  gatt?: {
    connect: () => Promise<{
      getPrimaryServices: () => Promise<
        Array<{
          getCharacteristics: () => Promise<
            Array<{
              properties: {
                write?: boolean;
                writeWithoutResponse?: boolean;
              };
              writeValue: (data: BufferSource) => Promise<void>;
              writeValueWithoutResponse?: (data: BufferSource) => Promise<void>;
            }>
          >;
        }>
      >;
    }>;
  };
};
