// The commands in src-tauri/src/lib.rs, they fail with a SetupError
import { invoke } from "@tauri-apps/api/core";

export type Device = { address: string; name: string };
export type Network = { ssid: string; signal: number; security: "open" | "psk" | "sae" | "unsupported" };
export type Connected = { address: string; ethernet: string; url: string };
export type Settings = { hostname: string; mmsi: string; loginPassword: string };
export type SetupError = { message: string; lost: boolean };

export const discover = () => invoke<Device[]>("discover");
export const open = (address: string) => invoke<Settings>("open", { address });
export const networks = () => invoke<Network[]>("networks");
export const connect = (ssid: string, password: string, settings: Settings) =>
  invoke<Connected>("connect", { ssid, password, settings });
export const close = () => invoke<void>("close");

export function toSetupError(error: unknown): SetupError {
  if (typeof error === "object" && error !== null && "message" in error) {
    return { message: String(error.message), lost: "lost" in error ? Boolean(error.lost) : true };
  }
  return { message: String(error), lost: true };
}
