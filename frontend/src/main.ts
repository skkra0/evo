import "./app.css";
import { mount } from "svelte";
import App from "./App.svelte";
import { GameView } from "./view";
import { connect, reconnectNow, type WsHandlers } from "./lib/ws";

const game = await GameView();

const handlers: WsHandlers = {
  onWorldInit: (points) => game.init(points),
  onTiles: (update) => game.updateTiles(update),
};

mount(App, {
  target: document.querySelector("#app")!,
  props: { reconnect: reconnectNow },
});

connect(handlers);
