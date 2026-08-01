import "./app.css";
import { mount } from "svelte";
import App from "./App.svelte";
import { GameView } from "./view";
import { connect, type WsHandlers } from "./lib/ws";

const game = await GameView();

const handlers: WsHandlers = {
  onWorldInit: (points) => game.init(points),
  onTiles: (tiles) => game.updateTiles(tiles),
};

mount(App, {
  target: document.querySelector("#app")!,
  props: { reconnect: () => connect(handlers) },
});

connect(handlers);
