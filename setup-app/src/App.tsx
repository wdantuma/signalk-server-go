import { type FormEvent, type ReactNode, useState } from "react";
import * as api from "./api";

type Step =
  | { name: "devices"; devices?: api.Device[] }
  | { name: "light"; device: api.Device }
  | { name: "settings" }
  | { name: "networks"; networks: api.Network[] }
  | { name: "password"; networks: api.Network[]; network: api.Network }
  | { name: "done"; ssid: string; connected: api.Connected };

export default function App() {
  const [step, setStep] = useState<Step>({ name: "devices" });
  // Kept with the address, for when the same Raspberry Pi has to be connected again
  const [settings, setSettings] = useState<api.Settings & { address: string }>();
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");

  // Shows what it is doing and goes to the step that comes out of it
  async function run(doing: string, action: () => Promise<Step>, whenLost?: string) {
    setBusy(doing);
    setError("");
    try {
      setStep(await action());
    } catch (e) {
      const { message, lost } = api.toSetupError(e);
      const text = message.charAt(0).toUpperCase() + message.slice(1);
      setError(lost && whenLost ? `${text}. ${whenLost}` : text);
      if (lost && step.name !== "devices") setStep({ name: "devices" });
    } finally {
      setBusy("");
    }
  }

  function goTo(next: Step) {
    setError("");
    setStep(next);
  }

  const search = () => run("Searching…", async () => ({ name: "devices", devices: await api.discover() }));

  const openDevice = (device: api.Device) =>
    run("Connecting…", async () => {
      const current = await api.open(device.address);
      if (settings?.address !== device.address) setSettings({ ...current, address: device.address });
      return { name: "light", device };
    });

  const findNetworks = () =>
    run("Searching for WiFi networks…", async () => ({ name: "networks", networks: await api.networks() }));

  const join = (ssid: string, password: string) =>
    run(
      `Connecting to ${ssid}, this can take a minute…`,
      async () => {
        const connected = await api.connect(ssid, password, {
          hostname: settings!.hostname,
          mmsi: settings!.mmsi,
          loginPassword: settings!.loginPassword,
        });
        await api.close();
        return { name: "done", ssid, connected };
      },
      "If it is not found any more, the setup did succeed.",
    );

  function startOver() {
    void api.close();
    goTo({ name: "devices" });
  }

  return (
    <main>
      <h1>Signal K setup</h1>
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      {busy && (
        <div className="busy" role="status">
          <span className="spinner" />
          {busy}
        </div>
      )}
      {/* Hidden and not removed, to keep what was typed when it fails */}
      <div hidden={busy !== ""}>
        {step.name === "devices" && (
          <Devices devices={step.devices} search={search} choose={openDevice} />
        )}
        {step.name === "light" && (
          <Light device={step.device} yes={() => goTo({ name: "settings" })} no={startOver} />
        )}
        {step.name === "settings" && settings && (
          <Settings
            settings={settings}
            change={(change) => setSettings({ ...settings, ...change })}
            submit={findNetworks}
            back={startOver}
          />
        )}
        {step.name === "networks" && settings && (
          <Networks
            device={settings.hostname}
            networks={step.networks}
            refresh={findNetworks}
            choose={(network) =>
              network.security === "open" ? join(network.ssid, "") : goTo({ ...step, name: "password", network })
            }
            back={() => goTo({ name: "settings" })}
          />
        )}
        {step.name === "password" && (
          <Password
            network={step.network}
            submit={(password) => join(step.network.ssid, password)}
            back={() => goTo({ name: "networks", networks: step.networks })}
          />
        )}
        {step.name === "done" && <Done {...step} />}
      </div>
    </main>
  );
}

function Devices(props: { devices?: api.Device[]; search: () => void; choose: (device: api.Device) => void }) {
  return (
    <section>
      {props.devices === undefined ? (
        <p>Switch on the Raspberry Pi, wait a minute and stay near it with this phone. You have 15 minutes for the setup.</p>
      ) : props.devices.length === 0 ? (
        <p>
          No Raspberry Pi found that waits for its setup. Its green light is on when it does. If it is not, switch the
          Raspberry Pi off and on. If it has been set up before, hold its setup button for 3 seconds.
        </p>
      ) : (
        <List>
          {props.devices.map((device) => (
            <Row key={device.address} onClick={() => props.choose(device)} detail={device.address}>
              {device.name}
            </Row>
          ))}
        </List>
      )}
      <button onClick={props.search}>{props.devices ? "Search again" : "Search"}</button>
    </section>
  );
}

function Light(props: { device: api.Device; yes: () => void; no: () => void }) {
  return (
    <section>
      <p>
        <strong>Does the green light on your Raspberry Pi blink evenly, twice a second?</strong>
      </p>
      <p>
        If not, {props.device.name} ({props.device.address}) is another device. Do not go on, it would get your passwords.
      </p>
      <button onClick={props.yes}>Yes, it blinks</button>
      <button className="secondary" onClick={props.no}>
        No
      </button>
    </section>
  );
}

function Settings(props: {
  settings: api.Settings;
  change: (change: Partial<api.Settings>) => void;
  submit: () => void;
  back: () => void;
}) {
  const { hostname, mmsi, loginPassword } = props.settings;
  const valid =
    /^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$/.test(hostname) &&
    /^([0-9]{9})?$/.test(mmsi) &&
    /^([ -~]{8,128})?$/.test(loginPassword);
  return (
    <Form submit={props.submit} back={props.back} button="Next" valid={valid}>
      <label>
        Name
        <input
          value={hostname}
          onChange={(e) => props.change({ hostname: e.target.value.toLowerCase().trim() })}
          maxLength={63}
          autoCapitalize="none"
          autoComplete="off"
          autoCorrect="off"
          spellCheck={false}
        />
      </label>
      <p>Only a-z, 0-9 and -. The address will be {hostname || "name"}.local, use another name for every Raspberry Pi.</p>
      <label>
        MMSI, optional
        <input
          value={mmsi}
          onChange={(e) => props.change({ mmsi: e.target.value.trim() })}
          inputMode="numeric"
          maxLength={9}
          autoComplete="off"
        />
      </label>
      <p>The 9 digits of the vessel.</p>
      <PasswordInput
        label="Login password, optional"
        value={loginPassword}
        change={(loginPassword) => props.change({ loginPassword })}
      />
      <p>Only to log in as user pi, at least 8 characters. Leave it empty if you do not need that.</p>
    </Form>
  );
}

function PasswordInput(props: { label: string; value: string; change: (value: string) => void; autoFocus?: boolean }) {
  const [show, setShow] = useState(false);
  return (
    <>
      <label>
        {props.label}
        <input
          type={show ? "text" : "password"}
          value={props.value}
          onChange={(e) => props.change(e.target.value)}
          autoCapitalize="none"
          autoComplete="off"
          autoCorrect="off"
          spellCheck={false}
          autoFocus={props.autoFocus}
        />
      </label>
      <label className="check">
        <input type="checkbox" checked={show} onChange={(e) => setShow(e.target.checked)} />
        Show password
      </label>
    </>
  );
}

function Networks(props: {
  device: string;
  networks: api.Network[];
  refresh: () => void;
  choose: (network: api.Network) => void;
  back: () => void;
}) {
  return (
    <section>
      <p>{props.networks.length ? `Choose the WiFi network for ${props.device}.` : `${props.device} sees no WiFi networks.`}</p>
      <List>
        {props.networks.map((network) => (
          <Row
            key={network.ssid}
            onClick={() => props.choose(network)}
            disabled={network.security === "unsupported"}
            detail={`${{ open: "No password, ", unsupported: "Not supported, ", psk: "", sae: "" }[network.security]}${network.signal}%`}
          >
            {network.ssid}
          </Row>
        ))}
      </List>
      <button onClick={props.refresh}>Search again</button>
      <button className="secondary" onClick={props.back}>
        Back
      </button>
    </section>
  );
}

function Password(props: { network: api.Network; submit: (password: string) => void; back: () => void }) {
  const [password, setPassword] = useState("");
  return (
    <Form submit={() => props.submit(password)} back={props.back} button="Connect" valid={password.length >= 8 && password.length <= 63}>
      <PasswordInput label={`Password of ${props.network.ssid}`} value={password} change={setPassword} autoFocus />
    </Form>
  );
}

function Done({ ssid, connected }: { ssid: string; connected: api.Connected }) {
  return (
    <section>
      <p>The setup is done, the Signal K server starts now.</p>
      <dl>
        <dt>Signal K, on {ssid}</dt>
        <dd>{connected.url}</dd>
        <dt>Address on the WiFi</dt>
        <dd>{connected.address}</dd>
        <dt>Address on the cabled network</dt>
        <dd>{connected.ethernet}</dd>
      </dl>
    </section>
  );
}

function Form(props: { submit: () => void; back: () => void; button: string; valid: boolean; children: ReactNode }) {
  function submit(e: FormEvent) {
    e.preventDefault();
    props.submit();
  }
  return (
    <form onSubmit={submit}>
      {props.children}
      <button disabled={!props.valid}>{props.button}</button>
      <button type="button" className="secondary" onClick={props.back}>
        Back
      </button>
    </form>
  );
}

const List = ({ children }: { children: ReactNode }) => <ul>{children}</ul>;

function Row(props: { onClick: () => void; disabled?: boolean; detail: string; children: ReactNode }) {
  return (
    <li>
      <button className="row" onClick={props.onClick} disabled={props.disabled}>
        <span>{props.children}</span>
        <small>{props.detail}</small>
      </button>
    </li>
  );
}
