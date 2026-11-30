// The built-in games' rules, written for Eris (DESIGN.md 14): short and
// practical for simple games, fuller where a game has more to it. The table
// doesn't enforce rules; these are for the players. Keys are the games' set
// names (server/gamesets.go). Lines starting "- " are points; a blank line
// starts a new paragraph.

export const GAME_GROUPS = [
  ['Classics', ['go9', 'go13', 'go19', 'reversi', 'backgammon', 'morris9', 'morris12', 'mancala']],
  ['Race games', ['chinese-checkers', 'chinese-checkers-6', 'ludo', 'snakes']],
  ['Chess family and Tafl', ['chess', 'shogi', 'xiangqi', 'hnefatafl', 'tablut']],
  ['Quick games', ['four', 'gomoku', 'tictactoe', 'checkers', 'draughts', 'draughts-russian', 'draughts-italian', 'draughts-turkish']],
  ['Cards and tiles', ['cards', 'cards-jokers', 'poker', 'cards-euchre', 'cards-piquet', 'pinochle', 'canasta', 'dominoes6', 'dominoes9', 'mahjong']],
]

// Decks that take a back colour when set out.
export const DECKS = new Set(['cards', 'cards-jokers', 'poker', 'cards-euchre', 'cards-piquet', 'pinochle', 'canasta'])

// Hundreds of card games' rules, kept by John McLeod (a link only: its text is its author's).
export const PAGAT = 'https://www.pagat.com/'

export const NAMES = {
  go9: 'Go (9x9)', go13: 'Go (13x13)', go19: 'Go (19x19)', reversi: 'Reversi', backgammon: 'Backgammon',
  morris9: "Nine Men's Morris", morris12: "Twelve Men's Morris", mancala: 'Mancala (Oware)',
  'chinese-checkers': 'Chinese Checkers (2)', 'chinese-checkers-6': 'Chinese Checkers (up to 6)', ludo: 'Ludo', snakes: 'Snakes and Ladders',
  chess: 'Chess', shogi: 'Shogi', xiangqi: 'Xiangqi', hnefatafl: 'Hnefatafl', tablut: 'Tablut',
  four: 'Four in a Row', gomoku: 'Gomoku', tictactoe: 'Tic-tac-toe', checkers: 'Checkers',
  cards: 'A deck of cards', 'cards-jokers': 'A deck with jokers', poker: 'Poker', 'cards-euchre': 'Euchre deck (24)', 'cards-piquet': '32-card deck',
  pinochle: 'Pinochle deck (48)', canasta: 'Canasta (two decks)', dominoes6: 'Dominoes (double six)', dominoes9: 'Dominoes (double nine)', mahjong: 'Mahjong',
  draughts: 'International Draughts', 'draughts-russian': 'Russian Draughts', 'draughts-italian': 'Italian Draughts', 'draughts-turkish': 'Turkish Draughts',
}

const GO = `Two players, Black and White, take turns placing one stone on an empty point (where the lines cross). Black goes first. Drag stones out of your bag onto the board.

- Stones next to each other along the lines form a group. A group's liberties are the empty points next to it.
- A group with no liberties left is captured: take its stones off the board (keep them: they count at the end).
- You may not place a stone where it would have no liberties, unless it captures something.
- Ko: you may not make a move that puts the board back exactly as it was after your previous move. (A single stone captured back and forth forever: play elsewhere first.)
- You may pass instead of placing a stone. Two passes in a row end the game.

Scoring (area scoring, the simplest): each player counts their stones on the board plus the empty points surrounded only by their stones. White adds 7.5 points (komi) for going second. More points wins.

Common choices: a handicap (Black places 2 to 9 stones on the star points first, and White gets no komi); counting captures and territory instead of area (Japanese style), which nearly always gives the same winner.`

const CARDS = `A standard deck: play any card game you like. Double-click the deck to draw into your hand, right-click it to deal, shuffle or gather the cards back.

For the rules of hundreds of card games (Hearts, Spades, Euchre, Rummy, Cribbage, Bridge and many more), see pagat.com: the button below opens it.`

const DOMINOES = `The Draw game, for 2 to 4 players. Everyone draws 7 tiles from the boneyard (5 each with four players at double nine: 9).

- The player with the highest double places it first (or the highest tile).
- In turn, place a tile with a matching number against an open end of the line. Doubles are placed across.
- If you can't play, draw from the boneyard until you can (in the Block game, you pass instead).
- The first to play all their tiles wins the hand and scores the pips left in everyone else's hands. If nobody can play, the lightest hand wins.
- Play to 100 (or 250 with double nine).`

export const RULES = {
  cards: CARDS,
  'cards-jokers': CARDS,
  'cards-euchre': CARDS,
  'cards-piquet': CARDS,
  pinochle: CARDS,
  canasta: CARDS,
  dominoes6: DOMINOES,
  dominoes9: DOMINOES,
  poker: `Texas Hold'em, the most played Poker. Chips are on at this table (the Chips panel); the D is the dealer button, which moves one seat to the left after each hand.

- The two players left of the dealer bet the small and big blinds (for example 5 and 10) before the cards.
- Deal two cards face down to each player (your hand: only you see them).
- Betting, starting left of the big blind: call (match the biggest bet), raise, or fold (give up the hand). A round ends when everyone still in has bet the same.
- The flop: three cards face up in the middle; a betting round (from the left of the dealer). The turn: a fourth card; betting. The river: a fifth; betting.
- Showdown: the best five-card hand from your two and the five in the middle wins the pot (Collect the bets, then Pay the pot).

Hands, best first: straight flush, four of a kind, full house, flush, straight, three of a kind, two pair, one pair, high card.

Other Poker: Omaha (four cards each, use exactly two), five-card draw, seven-card stud: same chips and deck.`,
  mahjong: `Hong Kong (Cantonese) rules, the most common. Four players, each a wind (East first). The wall is the shuffled tiles: draw from it; your rack (hand) is yours alone.

- Deal 13 tiles each (East takes 14 and starts by discarding one). Flowers and seasons are put aside face up, and you draw a replacement.
- On your turn, draw a tile, then discard one face up in the middle.
- You may take the last discard, out of turn, to complete a set and show it face up: a pung (three alike) or a kong (four alike, then draw a replacement). The player after the discarder may take it for a chow (three in a row in one suit).
- Mahjong (a win): 14 tiles in four sets and a pair; you may claim a discard for it, ahead of anyone else.
- Scoring is by faan (points for special hands: all one suit, all pungs, dragons, winds...); many tables agree a simple scale, or play with no scoring.

Riichi (Japanese) and Chinese Official rules use the same tiles with different scoring; agree which before you start.`,
  go9: GO,
  go13: GO,
  go19: GO,
  gomoku: `Two players take turns placing a stone on an empty point; Black goes first. The first to get five in an unbroken row, across, down or diagonally, wins.

- Stones are never moved or taken.
- Common choices: exactly five wins (six or more doesn't), or "freestyle" (five or more).
- If Black wins too easily, try "swap": the first player places two black stones and one white, and the second player chooses which colour to play.`,
  reversi: `Two players, Black and White; Black goes first. Discs are black on one side and white on the other (double-click or F flips one).

- On your turn, place a disc of your colour so that it traps one or more lines of your opponent's discs (across, down or diagonally) between it and another of your discs. Flip all the trapped discs to your colour.
- If you can't trap anything, you pass. If neither player can move, the game ends.
- The player with more discs of their colour on the board wins.`,
  backgammon: `Two players race their 15 checkers round the board and off it. Light moves from point 24 down to point 1 and bears off past point 1; dark moves the other way, from 1 up to 24.

- Roll both dice and move by each number: one checker by both, or two checkers by one each. Doubles are played four times.
- A point with two or more of your opponent's checkers is closed: you can't land there.
- Landing on a point with one opposing checker (a blot) hits it: it goes on the bar in the middle.
- With a checker on the bar, you must bring it back in first, into your opponent's home board (dark enters on points 1-6, light on 19-24), before moving anything else.
- When all 15 of your checkers are in your home board (light: 1-6; dark: 19-24), you may bear them off with exact rolls (or a higher roll from your farthest point).
- You must use both dice if you can; if only one can be played, play the higher if possible.

The first to bear off all their checkers wins: a single game. If the loser has borne off none, it's a gammon (double); if they still have a checker on the bar or in the winner's home board, a backgammon (triple).

The doubling cube (64): before rolling, a player may offer to double the stakes; the other accepts (and owns the cube, so only they may double next) or concedes.`,
  morris9: `Two players with nine pieces each.

- Placing: take turns putting a piece on any empty point.
- Moving: when all pieces are placed, take turns sliding a piece along a line to a next empty point.
- Three of your pieces in a row along a line is a mill: take one of your opponent's pieces off, but not one in a mill unless all of theirs are in mills.
- Flying (a common rule): a player down to three pieces may move a piece to any empty point.
- You lose when you're down to two pieces, or can't move.`,
  morris12: `As Nine Men's Morris, with twelve pieces each and the diagonal lines: three in a row along a diagonal is a mill too. If all 24 points fill up while placing, the game is a draw.`,
  mancala: `Oware, the best-known game of the Mancala family. Two players; each owns the six pits on their side. Four seeds start in each pit.

- On your turn, take all the seeds from one of your pits and sow them one by one into the following pits, going round anticlockwise (skipping the pit you emptied, if you go all the way round).
- If your last seed lands in an opponent's pit and makes it two or three, capture those seeds into your store, plus any pits just before it (on their side) that also hold two or three.
- You must leave your opponent seeds to play if you can.
- The game ends when someone has more than 24 seeds, or no one can move: the most seeds wins.

The number under each pit counts its seeds. Many families of Mancala exist (Kalah-style rules sow into your own store too); agree which before you start.`,
  'chinese-checkers': `Each player tries to move all ten marbles across the star into the opposite corner.

- On your turn, move one marble to a next empty hole, or jump: hop over a neighbouring marble (anyone's) into the empty hole beyond. You may keep jumping in one turn.
- Nothing is captured.
- The first to fill the opposite corner wins.`,
  'chinese-checkers-6': `As Chinese Checkers for two, with up to six players, each starting in a corner of their own colour and heading for the opposite one. With three players, use every other corner; take the unused marbles off.`,
  ludo: `Two to four players, each with four pieces in their coloured yard.

- Roll the die. A 6 lets a piece out onto your starting square; a 6 also gives you another roll.
- Move a piece clockwise round the track by the number rolled.
- Landing on an opponent's piece sends it back to its yard (except on the coloured starting squares, often treated as safe).
- After a full lap, a piece turns up your coloured home column; it needs an exact roll to reach the middle.
- The first to bring all four pieces home wins.`,
  snakes: `Two or more players race from square 1 to square 100.

- Roll the die and move your piece forward that many squares (along the rows, back and forth).
- Land at the bottom of a ladder: climb to its top. Land on a snake's head: slide down to its tail.
- Many play that you need the exact number to land on 100 (too high, and you stay put or bounce back).`,
  chess: `Two players, White (light) and Black; White moves first. Each turn, move one piece:

- King: one square any way. Queen: any distance in a straight line or diagonal. Rook: straight lines. Bishop: diagonals. Knight: an L (two then one), jumping over pieces. Pawn: one forward (two from its first square), capturing one diagonally forward.
- Capture by moving onto an opponent's piece.
- Castling: the king moves two squares toward a rook, which jumps to its other side, if neither has moved, the squares between are empty, and the king isn't in, through or into check.
- En passant: a pawn that just moved two squares can be captured by an opponent's pawn as if it had moved one.
- A pawn reaching the far side becomes a queen, rook, bishop or knight.
- Check: the king is attacked; you must get out of it. Checkmate (no way out) wins. No legal move but not in check is stalemate: a draw.`,
  checkers: `Two players move pieces diagonally forward on the dark squares; dark moves first.

- Capture by jumping over an opponent's piece into the empty square beyond; capturing is compulsory, and you keep jumping while you can.
- A piece reaching the far row is crowned (right-click it) and may then move and capture backwards too.
- You win when your opponent has no pieces or no moves.`,
  shogi: `Japanese chess. Two players; the one whose pieces point away from them is theirs. The player at the bottom (sente) moves first.

- King 王/玉: one square any way. Rook 飛: straight lines. Bishop 角: diagonals. Gold 金: one square any way but diagonally back. Silver 銀: one square diagonally or straight forward. Knight 桂: two forward and one sideways, jumping (forward only). Lance 香: any distance straight forward. Pawn 歩: one forward, capturing the same way.
- Captured pieces become yours: put them beside the board, and instead of moving you may drop one onto any empty square, turned to face your way (a pawn may not be dropped into a column where you already have an unpromoted pawn, nor to give checkmate at once).
- Promotion: a piece moving into, within or out of the far three rows may promote (right-click and Mark it): rook to dragon 龍, bishop to horse 馬 (each also moving one square any way); silver 全, knight 圭, lance 杏 and pawn と all move like a gold. Pieces that couldn't move any further must promote.
- Checkmate wins.`,
  xiangqi: `Chinese chess. Red (bottom) and Black; Red moves first. Pieces move on the points.

- General 帥/將: one point across or down, staying inside its palace (the box with the diagonals). The two generals may never face each other on an open line.
- Advisor 仕/士: one point diagonally, inside the palace. Elephant 相/象: exactly two points diagonally, not across the river, and blocked by a piece in between.
- Horse 傌/馬: one point straight then one diagonally outward; blocked if the first point is occupied.
- Chariot 俥/車: any distance in a straight line.
- Cannon 炮/砲: moves like a chariot, but captures by jumping exactly one piece (of either side) along the line.
- Soldier 兵/卒: one point forward; after crossing the river, also one point sideways.
- Checkmate, or leaving the opponent no legal move, wins.`,
  hnefatafl: `A Viking game. The defenders (light) protect their king (♚) in the middle; the attackers (dark) surround them. The attackers usually move first.

- Every piece, the king too, moves like a chess rook: any distance in a straight line, never jumping.
- Only the king may stop on the middle square (the throne) or the corners; others may pass through the empty throne.
- Capture an enemy piece by trapping it between two of yours along a line (moving into place does it; moving between two enemies yourself is safe). The corners and the empty throne count as enemies for this.
- The king is captured when attackers surround him on all four sides (or three, plus the throne).
- Defenders win if the king reaches a corner; attackers win by capturing him.

These are the common Copenhagen rules; many tables also let the king be captured against the board's edge or the throne, or win on reaching any edge.`,
  tablut: `A smaller Tafl game (9x9), from Lapland. As Hnefatafl, except the king wins by reaching any square on the board's edge, and is captured by attackers on all four sides (or two, once he has left the throne and its neighbouring squares).`,
  four: `Two players drop discs into the frame from the top, taking turns; a disc falls to the lowest free hole in its column (drag it there).

- The first to line up four of their colour, across, down or diagonally, wins.
- A full frame with no four in a row is a draw.`,
  tictactoe: `Two players, X and O, take turns putting their mark in an empty square. Three in a row, across, down or diagonally, wins; a full board without one is a draw.`,
  draughts: `International draughts, on 10x10. Light moves first.

- Men move one square diagonally forward, but capture forwards and backwards by jumping over an opponent's piece into the empty square beyond.
- Capturing is compulsory, and you must take the sequence that captures the most pieces; captured pieces come off at the end of the move.
- A man ending its move on the far row becomes a king (right-click and Crown it). Kings fly: they move any distance diagonally, and capture a piece any distance away, landing on any empty square beyond it.
- You win when your opponent can't move.`,
  'draughts-russian': `Russian draughts, on 8x8: as International draughts (flying kings, men capturing backwards), except you may choose any capturing sequence rather than the longest, and a man that reaches the far row during a capture is crowned at once and goes on capturing as a king.`,
  'draughts-italian': `Italian draughts, on 8x8 with the board turned. Men move and capture only forwards and can't capture kings; kings move one square. You must capture, and must choose the capture that takes the most pieces (then, with a king rather than a man, then the most kings).`,
  'draughts-turkish': `Turkish draughts (Dama), on 8x8 using every square. Pieces move one square forward or sideways (never diagonally), and capture by jumping forward or sideways. Capturing is compulsory and the longest sequence must be taken. A piece reaching the far row becomes a king, which moves any distance forward, back or sideways, like a rook.`,
}
