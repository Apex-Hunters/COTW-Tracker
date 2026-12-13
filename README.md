# COTW Tracker

**🇫🇷 Compagnon de chasse pour theHunter: Call of the Wild** · **🇬🇧 Hunting companion for theHunter: Call of the Wild**

Créé par / Made by **Lougan & Griidy**

[⬇️ Télécharger la dernière version / Download the latest version](../../releases/latest) · [Nexus Mods](https://www.nexusmods.com/thehuntercallofthewild/mods/1260)

---

## 🇫🇷 Français

COTW Tracker est un petit logiciel Windows (un seul `.exe`, sans installation) qui lit tes sauvegardes de theHunter: Call of the Wild **pendant que tu joues** et te montre ce qui se passe sur ta réserve.

### Fonctions

- **Fil en direct** des apparitions, disparitions et animaux abattus, avec un **mode compact** à garder par-dessus le jeu et des **bulles de notification** en jeu
- **Fiche espèce** : effectifs, diamants, fourrures rares, zones de besoin et leurs horaires
- **Groupes et individus** de chaque espèce, **meilleurs animaux** vivants sur la réserve
- **🔍 Recherche multi-réserves** : où trouver un diamant, un Great One ou une fourrure précise
- **Tableau de chasse**, **statistiques** (jour, semaine, mois, total), **stats de tir par arme**, **records personnels**
- **Résumé de session** à la fermeture du jeu, avec image à partager
- **Français / English** (noms des animaux compris), thèmes de couleur, unités kg/lb et m/yd, heure 24 h / 12 h
- Deux apparences au choix : **Classique** ou **Moderne**
- Lancement avec Windows, raccourci clavier global, **mises à jour automatiques**
- **🌐 Multijoueur** (via Radmin VPN) : l'hôte partage sa population, chacun voit les bêtes des amis en direct, avec un comparatif de la partie

### Installation

1. Télécharge `COTW_Tracker.zip` dans la [dernière version](../../releases/latest).
2. Décompresse-le **en entier** dans un dossier (l'exe a besoin du dossier `icons` à côté de lui).
3. Lance `COTW_Tracker.exe`. Windows peut afficher « Windows a protégé votre ordinateur » : clique sur *Informations complémentaires* → *Exécuter quand même* (le logiciel n'est pas signé).

Ensuite, le tracker te prévient tout seul quand une nouvelle version sort : un clic et il se met à jour.

Il fonctionne avec ou sans mods, en solo comme en multijoueur. Il **ne modifie jamais** tes sauvegardes.

---

## 🇬🇧 English

COTW Tracker is a small Windows app (a single `.exe`, no install) that reads your theHunter: Call of the Wild saves **while you play** and shows you what's happening on your reserve.

### Features

- **Live feed** of spawns, despawns and kills, with a **compact mode** to keep on top of the game and in-game **notification bubbles**
- **Species card**: numbers, diamonds, rare furs, need zones and their schedule
- **Groups and individuals** of each species, **best animals** alive on the reserve
- **🔍 Multi-reserve search**: where to find a diamond, a Great One or a specific fur
- **Harvest log**, **statistics** (day, week, month, all time), **shooting stats per weapon**, **personal records**
- **Session summary** when you close the game, with a shareable image
- **English / Français** (animal names included), colour themes, kg/lb and m/yd units, 24 h / 12 h clock
- Two appearances to choose from: **Classic** or **Modern**
- Start with Windows, global keyboard shortcut, **automatic updates**
- **🌐 Multiplayer** (via Radmin VPN): the host shares their population, everyone sees friends' kills live, with a party comparison

### Install

1. Download `COTW_Tracker.zip` from the [latest release](../../releases/latest).
2. Unzip **everything** into a folder (the exe needs the `icons` folder next to it).
3. Run `COTW_Tracker.exe`. Windows may show "Windows protected your PC": click *More info* → *Run anyway* (the app isn't signed).

After that, the tracker tells you when a new version is out: one click and it updates itself.

It works with or without mods, solo or multiplayer. It **never modifies** your saves.

---

## Journal des modifications / Changelog

Voir / See [CHANGELOG.md](CHANGELOG.md).

## Crédits / Credits

- **Lougan & Griidy** — création / creators
- Données des espèces / species data : fichiers du jeu + *Animal Population Changer – Revived* (MIT)
- Algorithme des fourrures / fur algorithm : xpltive / 0xSthSth1337

Projet de fans, non affilié à Expansive Worlds ni à Avalanche Studios. Les noms, icônes et données du jeu appartiennent à leurs propriétaires.
Fan project, not affiliated with Expansive Worlds or Avalanche Studios. Game names, icons and data belong to their owners.

## Pour les développeurs / For developers

- `app/` : code Go (Windows, WebView2) et interface `app/ui/index.html`
- `icons/` : icônes livrées avec l'exe / icons shipped with the exe
- `tools/data/` : génération de `app/data.json` à partir des fichiers du jeu / builds `app/data.json` from the game files (`COTW_ORG`, `COTW_STRINGS`)
