import "./app.css";
import { mount } from "svelte";
import App from "./App.svelte";
import { GameView } from "./view";
import { connect, type WsHandlers } from "./lib/ws";

const game = await GameView();

const handlers: WsHandlers = {
  onWorldInit: (points) => game.init(points),
  onOrgs: (ownedOrgs, allOrgs) => game.updateOrgs(ownedOrgs, allOrgs),
};

mount(App, {
  target: document.querySelector("#app")!,
  props: { reconnect: () => connect(handlers) },
});

connect(handlers);
