# Journal des modifications / Changelog

## v1.9.1 — 2026-12-13

### 🇫🇷 Français
- **Page mobile sur iPhone** : la page ne reste plus « en chargement » sans fin. Elle relit maintenant le tracker toutes les 2 secondes au lieu de garder une connexion ouverte en permanence. La petite vidéo du bouton 🔆 n'est plus chargée tant qu'on ne l'utilise pas.
- La page ne se redessine que si quelque chose a changé (moins de clignotements).

### 🇬🇧 English
- **Mobile page on iPhone**: the page no longer stays "loading" forever. It now checks the tracker every 2 seconds instead of keeping a connection open all the time. The 🔆 button's tiny video isn't loaded until you use it.
- The page only redraws when something changed (less flicker).

## v1.9.0 — 2026-12-13

### 🇫🇷 Français
- **Suivre le fil sur téléphone ou tablette** (Paramètres → 📱 Mobile) : active l'option, scanne le QR code avec l'appareil photo du téléphone, et le fil s'ouvre dans son navigateur, en direct. Rien à installer. Le téléphone doit être sur le même Wi-Fi que le PC.
- La page affiche la réserve où tu joues (animaux, diamants, fourrures rares, heure en jeu, série, non récupérés) et le fil avec ses filtres (Tout, Or et +, Rares, Apparitions, Abattus). Langue, thème et unités suivent ceux du PC.
- Bouton 🔆 pour **garder l'écran du téléphone allumé** pendant la chasse.
- « Ajouter à l'écran d'accueil » dans le navigateur du téléphone en fait une appli.
- Page en lecture seule, éteinte par défaut, ouverte seulement aux appareils du réseau local et avec le code du QR code. « Nouveau code » déconnecte tous les appareils. À la première activation, Windows demande l'autorisation du pare-feu : accepte.

### 🇬🇧 English
- **Follow the feed on a phone or tablet** (Settings → 📱 Mobile): turn the option on, scan the QR code with the phone's camera, and the feed opens live in its browser. Nothing to install. The phone must be on the same Wi-Fi as the PC.
- The page shows the reserve you're playing (animals, diamonds, rare furs, in-game time, streak, unrecovered) and the feed with its filters (All, Gold & up, Rare, Spawns, Killed). Language, theme and units follow the PC's.
- 🔆 button to **keep the phone's screen on** while hunting.
- "Add to Home screen" in the phone's browser turns it into an app.
- Read-only page, off by default, open only to devices on the local network and with the QR code's code. "New code" disconnects every device. The first time, Windows asks for firewall permission: allow it.

## v1.8.3 — 2026-12-13

### 🇫🇷 Français
- **Infos de version dans l'exe** : nom du produit, version, auteurs et lien du projet apparaissent dans Propriétés → Détails. Ça aide Windows et les antivirus à reconnaître le tracker.
- Le nom français d'Emerald Coast s'affiche enfin : « Côte d’Émeraude, Australie ».

### 🇬🇧 English
- **Version info in the exe**: product name, version, authors and project link show in Properties → Details. It helps Windows and antivirus software recognize the tracker.
- Emerald Coast's French name finally shows: "Côte d’Émeraude, Australie".

## v1.8.2 — 2026-12-13

### 🇫🇷 Français
- **Bête à terre et disparition fusionnées** : quand une bête tombe, sa disparition de la population ne fait plus une ligne « Disparu » à part. La ligne « À terre » prend tout de suite l'espèce, le niveau, le sexe, le poids, le TR et la fourrure, puis devient « Abattu » à la récupération. Valable pour tes bêtes et celles de tes amis.
- Logos des réserves **Intisuyu (Pérou)** et **Goodnight Ranch (Texas)** ajoutés.

### 🇬🇧 English
- **Downed animal and disappearance merged**: when an animal falls, its disappearance from the population no longer makes a separate "Despawned" line. The "Down" line right away gets the species, level, sex, weight, TR and fur, then becomes "Harvested" at recovery. Works for your animals and your friends'.
- Added the **Intisuyu (Peru)** and **Goodnight Ranch (Texas)** reserve logos.

## v1.8.1 — 2026-12-13

### 🇫🇷 Français
- **Tes propres bêtes (à terre puis prélevées) s'affichent même si l'horloge de ton PC ne correspond pas à l'heure écrite par le jeu.** Avant, un écart de plus de quelques minutes empêchait de compléter la bête à terre et d'ajouter le prélèvement. Le tracker se fie désormais au moment où il voit la bête apparaître.
- **Multijoueur** : les bêtes des amis ne dépendent plus non plus de l'horloge de chaque PC.
- **Le multi repasse sur « Off » au lancement du tracker, quand le jeu est fermé, et chez l'invité quand l'hôte est injoignable ou refuse le code pendant 15 minutes.** Les codes sont gardés : un clic suffit pour reprendre.
- L'onglet Multijoueur et la fenêtre « Comparer » signalent un ami dont le tracker n'est pas à jour.
- Nouveau bouton « Ouvrir le dossier des journaux » (Paramètres → À propos) : le fichier diag.log note ce que le tracker détecte (bêtes à terre, prélèvements, échanges en multi), pour comprendre un souci.

### 🇬🇧 English
- **Your own animals (down, then harvested) show even if your PC's clock doesn't match the time written by the game.** Before, a gap of more than a few minutes stopped the downed animal from being completed and the harvest from being added. The tracker now relies on the moment it sees the animal appear.
- **Multiplayer**: friends' animals no longer depend on each PC's clock either.
- **Multiplayer goes back to "Off" when the tracker starts, when the game is closed, and for a guest when the host can't be reached or refuses the code for 15 minutes.** Codes are kept: one click to resume.
- The Multiplayer tab and the "Compare" window flag a friend whose tracker isn't up to date.
- New "Open the logs folder" button (Settings → About): diag.log records what the tracker detects (downed animals, harvests, multiplayer exchanges), to help understand an issue.

## v1.8.0 — 2026-12-13

### 🇫🇷 Français
- **Bête à terre** : dès qu'une bête tombe, une ligne « À terre · à récupérer » apparaît dans le fil (et une bulle en jeu), sans attendre qu'elle soit récupérée. Le jeu n'écrit l'espèce qu'à la récupération : la ligne se complète alors toute seule (espèce, TR, fourrure, médaille).
- **Multijoueur** : les bêtes à terre de tes amis s'affichent aussi tout de suite chez toi, avec leur nom, puis se complètent à la récupération.
- **Tes propres prélèvements s'affichent toujours dans ton fil**, même quand la population de la réserve ne bouge pas (cas fréquent en multi : avant, chaque joueur voyait les bêtes des autres mais pas les siennes).
- Si la disparition de la bête arrive plus tard dans la population, elle complète la ligne (niveau, sexe, poids) au lieu de faire un doublon.

### 🇬🇧 English
- **Animal down**: as soon as an animal falls, a "Down · to recover" line shows in the feed (and an in-game bubble), without waiting for it to be recovered. The game only writes the species at recovery: the line then fills itself in (species, TR, fur, medal).
- **Multiplayer**: your friends' downed animals also show right away for you, with their name, then fill in at recovery.
- **Your own harvests always show in your feed**, even when the reserve's population doesn't change (common in multiplayer: before, each player saw the others' animals but not their own).
- If the animal's disappearance shows up later in the population, it completes the line (level, sex, weight) instead of making a duplicate.

## v1.7.3 — 2026-12-13

### 🇫🇷 Français
- **Mode compact : la souris passe à travers la petite fenêtre quand le jeu est au premier plan**, comme pour les bulles. Elle ne peut plus récupérer la souris ni le focus en pleine partie. Pour la déplacer ou changer son opacité, quitte le jeu un instant (Alt+Tab) : elle redevient cliquable.
- Le résumé de session ne s'ouvre plus jamais pendant que le jeu tourne (il attend la fermeture du jeu).

### 🇬🇧 English
- **Compact mode: the mouse goes through the small window while the game is in front**, like for bubbles. It can no longer grab the mouse or the focus mid-game. To move it or change its opacity, leave the game for a moment (Alt+Tab): it becomes clickable again.
- The session summary never opens while the game is running (it waits for the game to close).

## v1.7.2 — 2026-12-13

### 🇫🇷 Français
- **Mode compact : la petite fenêtre ne vole plus le focus au jeu.** Elle s'affiche (F10, lancement du jeu…) sans passer au premier plan du clavier, et un clic dessus ne retire plus le focus au jeu.
- **Mode compact qui s'adapte à la largeur** : quand on réduit la petite fenêtre, les colonnes les moins utiles se masquent (fourrure, puis niveau, puis poids) au lieu de cacher les infos.
- **Bulles en jeu** : une bête abattue reste affichée **1 minute** ; les apparitions et disparitions restent 20 s.
- **Multijoueur** : l'hôte reçoit bien les bulles et les lignes « Abattu » des bêtes de ses invités (le journal d'un invité pouvait indiquer la réserve de sa partie solo).

### 🇬🇧 English
- **Compact mode: the small window no longer steals focus from the game.** It shows up (F10, game launch…) without taking keyboard focus, and clicking it no longer takes focus away from the game.
- **Compact mode adapts to its width**: when the small window is made narrower, the least useful columns hide (fur, then level, then weight) instead of the info being cut off.
- **In-game bubbles**: a killed animal stays on screen for **1 minute**; spawns and disappearances stay 20 s.
- **Multiplayer**: the host now gets the bubbles and "Killed" lines for their guests' animals (a guest's log could carry their solo game's reserve).

## v1.7.1 — 2026-12-13

### 🇫🇷 Français
- **Apparence Moderne** : « Suivre la réserve actuelle » est de retour dans la liste des réserves (en haut à gauche). Quand elle est choisie, le nom de la réserve suivie s'affiche à côté.

### 🇬🇧 English
- **Modern appearance**: "Follow current reserve" is back in the reserve list (top left). When it's selected, the followed reserve's name shows next to it.

## v1.7.0 — 2026-12-13

### 🇫🇷 Français
- **Nouvelle apparence « Moderne »**, au choix dans ⚙ Paramètres → Général → Apparence. L'apparence « Classique » reste celle par défaut et ne change pas.
- En Moderne : les espèces en bandeau sur toute la largeur (flèches ‹ › et molette pour faire défiler), le fil en direct en cartes (icône, statut, TR), et à droite la carte de la réserve (logo, animaux, heure en jeu, série, non récupérés), les **meilleures proies de la réserve** et les **zones de besoin actives**.
- La fiche d'une espèce, le tableau de chasse, les meilleurs animaux et la recherche s'ouvrent dans un volet sur le côté (clic sur une espèce, une ligne du fil ou un bouton du haut ; Échap ou ✕ pour fermer).
- Le mode compact, les bulles en jeu, les thèmes et le multijoueur fonctionnent pareil dans les deux apparences.

### 🇬🇧 English
- **New "Modern" appearance**, to pick in ⚙ Settings → General → Appearance. The "Classic" appearance stays the default and doesn't change.
- In Modern: species in a full-width strip (‹ › arrows and mouse wheel to scroll), the live feed as cards (icon, status, TR), and on the right the reserve card (logo, animals, in-game time, streak, unrecovered), the **best prey on the reserve** and the **active need zones**.
- A species sheet, the harvest log, the best animals and search open in a side panel (click a species, a feed line or a top button; Esc or ✕ to close).
- Compact mode, in-game bubbles, themes and multiplayer work the same in both appearances.

## v1.6.0 — 2026-12-13

### 🇫🇷 Français
- **Prélèvements partagés en multijoueur** : quand un ami récupère une bête, elle apparaît dans ton fil (« Abattu », avec son nom) et une bulle s'affiche en jeu, par ex. « Griidy a abattu ». Ça marche dans les deux sens, hôte et invités. Ces bêtes ne vont pas dans ton tableau de chasse ni dans tes statistiques.
- **Nom du joueur** : ton pseudo Steam (le même que dans le jeu), lu automatiquement. Tu peux le changer dans ⚙ Paramètres → 🌐 Multijoueur.
- **Partie entre amis** : lien « 👥 Comparer » sous la réserve dès qu'un ami est connecté. Comparatif en direct de la session de chacun, en bâtons : bêtes récupérées, meilleur trophée, or et mieux, plus long tir, précision.
- Le **résumé de session** (et son image) ajoute ce comparatif quand tu as joué avec des amis.
- **Nouvelle réserve du jeu** : au lieu de « Aucune réserve détectée », le tracker affiche « Réserve pas encore prise en charge » en attendant sa mise à jour.
- Hôte et invités doivent tous être en v1.6.0 pour les prélèvements partagés et le comparatif.

### 🇬🇧 English
- **Shared harvests in multiplayer**: when a friend recovers an animal, it shows up in your feed ("Killed", with their name) and an in-game bubble pops up, e.g. "Griidy killed". It works both ways, host and guests. These animals don't go into your harvest log or statistics.
- **Player name**: your Steam name (the same as in the game), read automatically. You can change it in ⚙ Settings → 🌐 Multiplayer.
- **Hunting party**: "👥 Compare" link under the reserve as soon as a friend is connected. Live bar-chart comparison of everyone's session: animals harvested, best trophy, gold or better, longest shot, accuracy.
- The **session summary** (and its image) adds this comparison when you played with friends.
- **New reserve in the game**: instead of "No reserve detected", the tracker shows "Reserve not supported yet" until its update.
- Host and guests all need v1.6.0 for shared harvests and the comparison.

## v1.5.0 — 2026-12-13

### 🇫🇷 Français
- **Paramètres en onglets** : Général (langue, thème, unités, heure), En jeu (affichage en jeu, mode compact, raccourci), Démarrage (lancer avec Windows, résumé de session), 🌐 Multijoueur et À propos. Les Paramètres se rouvrent sur le dernier onglet utilisé.
- **Multijoueur plus simple, avec Radmin VPN** : l'hôte n'a plus qu'un code à copier (son adresse Radmin + un code, ex. `26.11.22.33/ABC123`) ; l'invité le colle et la connexion part toute seule. Plus rien à ouvrir sur la box.
- Si Radmin VPN n'est pas lancé, l'onglet Multijoueur explique quoi faire en 3 étapes, avec un lien de téléchargement.
- **Plus sûr** : seuls les PC du réseau Radmin peuvent lire la population de l'hôte.

### 🇬🇧 English
- **Tabbed settings**: General (language, theme, units, clock), In game (in-game display, compact mode, shortcut), Startup (start with Windows, session summary), 🌐 Multiplayer and About. Settings reopen on the last tab used.
- **Simpler multiplayer, with Radmin VPN**: the host only has one code to copy (their Radmin address + a code, e.g. `26.11.22.33/ABC123`); the guest pastes it and connects right away. Nothing to open on the router any more.
- If Radmin VPN isn't running, the Multiplayer tab explains what to do in 3 steps, with a download link.
- **Safer**: only PCs on the Radmin network can read the host's population.

## v1.4.0 — 2026-12-13

### 🇫🇷 Français
- **Multijoueur : partage de la population.** En multi, seul le jeu de l'hôte enregistre les animaux : le fil des invités ne bougeait donc pas. Dans ⚙ Paramètres → Multijoueur, l'hôte choisit « Je suis l'hôte » et donne son code ; l'invité choisit « Je suis invité » et colle le code. Le fil, la population et la réserve de l'invité suivent alors ceux de l'hôte, en direct. Les prélèvements, tirs, statistiques et sessions de chacun restent les siens.
- Par Internet, l'hôte doit ouvrir le port TCP 47812 sur sa box, ou jouer avec ses amis sur un réseau virtuel (Radmin VPN, ZeroTier…). Le partage est en lecture seule et protégé par un code.
- **Plus de blocage du tracker** : une erreur pendant la lecture d'une sauvegarde ne fige plus la fenêtre. Elle est notée dans `errors.log` (dossier `%APPDATA%\COTW Tracker`).
- Les sauvegardes sont lues **sans gêner le jeu** : il peut les enregistrer ou les remplacer pendant la lecture. Un fichier en cours d'écriture est relu au tour suivant.

### 🇬🇧 English
- **Multiplayer: population sharing.** In multiplayer, only the host's game saves the animals, so the guests' feed stayed still. In ⚙ Settings → Multiplayer, the host picks "I'm the host" and gives their code; the guest picks "I'm a guest" and pastes the code. The guest's feed, population and reserve then follow the host's, live. Everyone's harvests, shots, statistics and sessions stay their own.
- Over the Internet, the host must open TCP port 47812 on their router, or play with friends on a virtual network (Radmin VPN, ZeroTier…). Sharing is read-only and protected by a code.
- **No more tracker freezes**: an error while reading a save no longer locks up the window. It is written to `errors.log` (`%APPDATA%\COTW Tracker` folder).
- Saves are read **without getting in the game's way**: it can save or replace them while they are being read. A file that is still being written is read again on the next pass.

## v1.3.0 — 2026-12-08

### 🇫🇷 Français
- **Compatible avec le patch 9.4** du jeu (8 décembre 2026).
- **Nouvelle réserve : Texas** (Goodnight Ranch) — fil en direct, bulles, fiche des espèces, zones de besoin et tableau de chasse.
- **Nouvelles espèces** : porc sauvage, oryx à cornes en cimeterre (avec son Great One), Ankole-Watusi et cerf du père David.
- **Mississippi Acres** : le cochon sauvage y est remplacé par le **porc sauvage**, comme dans le jeu.
- **Fourrures mises à jour** : nouvelles fourrures rares pour le wapiti des Rocheuses (leucique, mélanique, érythristique) et le wapiti de Roosevelt (pie, leucique, érythristique), et fourrures d'événement ajoutées au jeu.
- Les niveaux (1 à 5) des 4 nouvelles espèces sont encore des **estimations** : ils seront affinés.

### 🇬🇧 English
- **Compatible with game patch 9.4** (December 8, 2026).
- **New reserve: Texas** (Goodnight Ranch) — live feed, notifications, species sheets, need zones and harvest log.
- **New species**: Wild Hog, Scimitar-Horned Oryx (with its Great One), Ankole-Watusi and Père David's Deer.
- **Mississippi Acres**: the Feral Pig is replaced there by the **Wild Hog**, as in the game.
- **Updated furs**: new rare furs for the Rocky Mountain Elk (leucistic, melanistic, erythristic) and the Roosevelt Elk (piebald, leucistic, erythristic), plus event furs added to the game.
- Levels (1 to 5) of the 4 new species are still **estimates**: they will be refined.

## v1.2.4 — 2026-12-06

### 🇫🇷 Français
- **Résumé de session** : il s'ouvre beaucoup plus vite après la fermeture du jeu (environ 10 s au lieu de 20 à 25 s).

### 🇬🇧 English
- **Session summary**: it now opens much faster after you close the game (about 10 s instead of 20 to 25 s).

## v1.2.3 — 2026-12-06

### 🇫🇷 Français
- **Correction** : le raccourci clavier marche maintenant **en jeu**. theHunter bloque les raccourcis des autres applications quand il est au premier plan ; le tracker lit donc directement la touche choisie pendant que le jeu est actif (seulement cette touche et Ctrl / Alt / Maj).

### 🇬🇧 English
- **Fix**: the keyboard shortcut now works **in game**. theHunter blocks other apps' shortcuts while it is in front, so the tracker now reads the chosen key directly while the game is active (only that key and Ctrl / Alt / Shift).

## v1.2.2 — 2026-12-06

### 🇫🇷 Français
- **Raccourci clavier** : il est maintenant sur **F10** par défaut (Ctrl et T servent déjà dans le jeu). Si tu avais gardé l'ancien Ctrl+Alt+T, il passe tout seul sur F10.
- Tu peux choisir **une touche seule** que le jeu n'utilise pas : F1 à F12, Inser, Début, Fin, Pg préc, Pg suiv, Pause ou Arrêt défil (avec ou sans Ctrl / Alt / Maj). Paramètres → Raccourci clavier → Modifier.

### 🇬🇧 English
- **Keyboard shortcut**: it is now **F10** by default (Ctrl and T are already used in the game). If you still had the old Ctrl+Alt+T, it switches to F10 automatically.
- You can pick **a single key** the game doesn't use: F1 to F12, Insert, Home, End, Page Up, Page Down, Pause or Scroll Lock (with or without Ctrl / Alt / Shift). Settings → Keyboard shortcut → Change.

## v1.2.1 — 2026-12-06

### 🇫🇷 Français
- **Notifications en jeu** : les bulles restent maintenant **20 s** à l'écran (au lieu de 10 s) avant de s'effacer en fondu.

### 🇬🇧 English
- **In-game notifications**: bubbles now stay on screen for **20 s** (instead of 10 s) before fading out.

## v1.2.0 — 2026-12-06

### 🇫🇷 Français
- **Notifications en jeu** : une bulle aux bords arrondis s'affiche en haut à gauche de l'écran pendant 10 s à chaque apparition (vert), disparition (rouge) ou bête abattue (orange), avec la médaille si c'est or ou mieux, puis s'efface en fondu. Jusqu'à 10 bulles à la fois. Les filtres du fil s'appliquent aussi aux bulles.
- **Affichage en jeu** (Paramètres) : choisis entre **Compact**, **Notifications**, **Les deux** ou **Aucun**.
- **Raccourci clavier** : il passe maintenant d'un affichage à l'autre, avec une bulle qui indique ton choix. **Correction** : le raccourci n'était pas toujours reçu ; il est désormais géré à part de la fenêtre.
- **Mode compact** : la petite fenêtre s'ouvre en haut à gauche (les infos du jeu sont à droite) et revient à l'endroit où tu l'as déplacée.

### 🇬🇧 English
- **In-game notifications**: a rounded bubble shows in the top-left corner of the screen for 10 s on each spawn (green), despawn (red) or kill (orange), with the medal when it's gold or better, then fades out. Up to 10 bubbles at once. The feed filters also apply to bubbles.
- **In-game display** (Settings): choose **Compact**, **Notifications**, **Both** or **None**.
- **Keyboard shortcut**: it now switches between displays, with a bubble showing your choice. **Fix**: the shortcut was not always received; it is now handled separately from the window.
- **Compact mode**: the small window opens in the top-left corner (the game shows its info on the right) and comes back where you moved it.

## v1.1.1 — 2026-12-06

### 🇫🇷 Français
- **Correction** : après une mise à jour, la fenêtre « Nouveautés » n'affiche plus par erreur le bouton « Mettre à jour maintenant ».
- Quand une mise à jour est disponible, la pastille verte apparaît aussi dans **Paramètres → À propos**, avec un bouton **Installer**.

### 🇬🇧 English
- **Fix**: after an update, the "What's new" window no longer shows the "Update now" button by mistake.
- When an update is available, the green dot also shows in **Settings → About**, with an **Install** button.

## v1.1.0 — 2026-12-06

### 🇫🇷 Français
- **Mode compact** : l'opacité se règle directement depuis la petite fenêtre, avec le curseur ◐ en haut à droite. Plus besoin d'ouvrir les Paramètres.

### 🇬🇧 English
- **Compact mode**: adjust the opacity right from the small window with the ◐ slider at the top right. No need to open Settings anymore.

## v1.0.0 — 2026-12-06

### 🇫🇷 Français
- **Première version publique** de COTW Tracker, par Lougan & Griidy
- Fil en direct des apparitions, disparitions et animaux abattus, mode compact
- Fiche espèce, zones de besoin, groupes et individus, meilleurs animaux de la réserve
- Recherche dans toutes tes réserves (diamants, Great Ones, fourrures rares…)
- Tableau de chasse, statistiques, stats de tir par arme, records personnels
- Résumé de session avec image à partager
- Français / English, 8 thèmes de couleur, unités et format de l'heure au choix
- Lancement avec Windows, raccourci clavier global
- **Mises à jour automatiques** : le tracker te prévient et se met à jour en un clic

### 🇬🇧 English
- **First public release** of COTW Tracker, by Lougan & Griidy
- Live feed of spawns, despawns and kills, compact mode
- Species card, need zones, groups and individuals, best animals on the reserve
- Search all your reserves (diamonds, Great Ones, rare furs…)
- Harvest log, statistics, shooting stats per weapon, personal records
- Session summary with a shareable image
- English / Français, 8 colour themes, choice of units and clock format
- Start with Windows, global keyboard shortcut
- **Automatic updates**: the tracker tells you and updates itself in one click
