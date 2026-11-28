/**
 * How Flare's art is meant to be shown, written into the pack so the game
 * reads it instead of assuming it (docs/art_spec.md, sections 2 to 6).
 * Another art source brings a profile of its own; the client stays the same.
 */

/** Sound candidates in groups, best first; `{body}`, `{sprite}`, `{kind}`, `{material}` are filled in by the game. */
type SoundGroups = readonly (readonly string[])[];

const BLADES = ["melee_attack", "melee_attack_2", "melee_attack_3"];
const STEPS = ["steps/step_leather1", "steps/step_leather2", "steps/step_leather3", "steps/step_leather4"];

export const FLARE_PRESENTATION = {
  /** Flare's art is drawn at twice the size the game shows it. */
  artScale: 0.5,
  /**
   * The sheet row of each facing, in the order N, NE, E, SE, S, SW, W, NW:
   * Flare's rows start at west and go clockwise.
   */
  directions: { rows: [3, 4, 5, 6, 7, 0, 1, 2], facingCamera: 6, ground: 0 },
  /** The game's kinds of action, each to the first of Flare's actions a sprite has. */
  actions: {
    idle: ["stance"],
    move: ["run"],
    attack: ["swing"],
    cast: ["cast", "swing"],
    hurt: ["hit"],
    die: ["die", "critdie"],
    loot: ["power"],
  },
  /** Heights above the feet, in art pixels: names, items' names, speech and numbers. */
  labels: { actor: 132, item: 64, speech: 168, numbers: 150 },
  /** What each body wears with nothing on: Flare's default clothes and a head. */
  bodies: {
    male: { base: { chest: "default_chest", legs: "default_legs", feet: "default_feet", hands: "default_hands", head: "head_short" } },
    female: { base: { chest: "default_chest", legs: "default_legs", feet: "default_feet", hands: "default_hands", head: "head_long" } },
  },
  defaultTileset: "grassland",
  /** What stands in for art the pack lacks. */
  fallbacks: { enemy: "antlion", loot: "pouch" },
  /** What an item is made of, by its ground art: it picks the sound of picking it up. */
  materials: {
    dagger: "metal",
    shortsword: "metal",
    longsword: "metal",
    greatsword: "metal",
    hand_axe: "metal",
    battle_axe: "metal",
    infantry_axe: "metal",
    mace: "metal",
    maul: "metal",
    war_hammer: "metal",
    smith_hammer: "metal",
    zweihander: "metal",
    buckler: "metal",
    shield: "metal",
    steel_armor: "metal",
    leather_armor: "leather",
    boots: "leather",
    clothes: "cloth",
  },
  /** For each kind of subject, the sounds of each event; anything left out is silent. */
  soundTable: {
    player: {
      swing: [BLADES],
      hit: [["{body}_hit"], ["male_hit"]],
      die: [["{body}_die"], ["male_die"]],
      step: [STEPS],
      levelUp: [["level_up"]],
      cast: [["powers/warcry"]],
    },
    monster: {
      swing: [["enemies/{sprite}_phys"], ["enemies/{kind}_phys"], ["melee_attack"]],
      hit: [["enemies/{sprite}_hit"], ["enemies/{kind}_hit"], ["male_hit"]],
      die: [["enemies/{sprite}_die"], ["enemies/{kind}_die"], ["male_die"]],
      cast: [["powers/warcry"], ["powers/quake"]],
    },
    item: {
      pickUp: [["inventory/inventory_{material}"], ["flying_loot"]],
      equip: [["inventory/inventory_{material}"], ["flying_loot"]],
      use: [["inventory/inventory_potion"]],
      coins: [["inventory/inventory_coins"]],
    },
    npc: {},
  } satisfies Record<string, Record<string, SoundGroups>>,
  /**
   * Skill and combat effects, made from Flare's power animations
   * (animations/powers/<sprite>.txt) and packed under sprites/effects.
   * Light, fire and magic add their light to what is under them; marks on
   * the ground are drawn under the actors (docs/art_spec.md §5).
   */
  effects: {
    cleave: { sprite: "cleave", action: "power", blend: "add", layer: "over", scale: 1, directional: true },
    quake: { sprite: "quake", action: "power", blend: "normal", layer: "ground", scale: 1, variants: 3 },
    blast: { sprite: "blast", action: "power", blend: "add", layer: "over", scale: 0.6 },
    heal: { sprite: "heal", action: "power", blend: "add", layer: "over", scale: 1 },
    runes: { sprite: "runes", action: "power", blend: "add", layer: "ground", scale: 1, variants: 3 },
    shield: { sprite: "shield", action: "power", blend: "add", layer: "over", scale: 1 },
    lightning: { sprite: "lightning", action: "power", blend: "add", layer: "over", scale: 1 },
    fireball: { sprite: "fireball", action: "power", blend: "add", layer: "over", scale: 1, directional: true },
    freeze: { sprite: "freeze", action: "power", blend: "add", layer: "ground", scale: 1, variants: 3 },
    spark_red: { sprite: "spark_red", action: "power", blend: "add", layer: "over", scale: 1, variants: 2 },
    spark_blue: { sprite: "spark_blue", action: "power", blend: "add", layer: "over", scale: 1, variants: 2 },
  } as Readonly<
    Record<
      string,
      {
        sprite: string;
        action: string;
        blend: "normal" | "add";
        layer: "ground" | "over";
        scale: number;
        /** Drawn in the direction its user faces (a slash, a missile). */
        directional?: boolean;
        /** How many looks it has in its first directions; one is picked at random each time. */
        variants?: number;
      }
    >
  >,
} as const;
