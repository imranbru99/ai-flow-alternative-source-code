package app

import "github.com/imranbru99/ai-flow-alternative-source-code/internal/platform"

// Brand is the product description used on every page.
var Brand = platform.Brand{
	Name: "Pasteup", Tagline: "The sheet where creative work lies side by side",
	Description: "Pasteup is a self-hosted canvas for creative work with texts, tables, pictures and AI models. Every node shows its result. Lay versions side by side, choose, and only what really changed is made again.",
	Repo:        "https://github.com/imranbru99/ai-flow-alternative-source-code",
	Features: []platform.Feature{
		{Icon: "layers", Title: "Every node shows what it made", Text: "Texts, tables and pictures lie on one sheet, joined by lines. You see the result of each step and not just a green tick."},
		{Icon: "check", Title: "Versions side by side", Text: "Give a node up to eight versions with other words, colours or models. A person marks the chosen one, and everything after it follows."},
		{Icon: "bolt", Title: "Only what changed is made again", Text: "Results are recognised by their exact inputs and settings. Go back to an older wording and its result is there at once, without a new request."},
		{Icon: "card", Title: "The price before the request", Text: "Before a model is asked, you see which nodes are concerned, how many requests go out and what they cost at most. You set the limit."},
		{Icon: "file", Title: "Useful without a model", Text: "Template, split, join, check copy, calculate, filter, crop, resize, lettering, main colours, contrast, contact sheet and drawings follow exact rules and are free."},
		{Icon: "list", Title: "One result for each row", Text: "Point a node at a table and it makes one text or picture per row. For single rows you can choose another version."},
		{Icon: "clock", Title: "Every step can be opened again", Text: "Each result tells what it was made from. Any earlier state of the sheet opens with the results that belonged to it."},
		{Icon: "share", Title: "Groups become parts", Text: "Turn a few nodes into one node with a small form and use it on every sheet. Sheets keep their version until somebody moves on."},
		{Icon: "globe", Title: "Forms for people outside", Text: "Partners fill in three fields and get their poster. They never see the sheet. Daily uses, money and storage time have limits."},
		{Icon: "users", Title: "Several people, nothing overwritten", Text: "You see the pointers of the others. If two people change the same setting, the second one gets to see both wordings. Undo takes back only your own steps."},
		{Icon: "chat", Title: "Comments where they belong", Text: "Remarks hang on the node they are about. A list shows what is still open."},
		{Icon: "folder", Title: "Take everything along", Text: "Download all results with a list of their origin, or the whole sheet as one file. Keys and addresses are never in it."},
	},
	FAQ: []platform.QA{
		{Q: "Do I need an AI model?", A: "No. All exact nodes, versions, history, rows, parts, forms, presentations and exports work without one. The sample sheets are made completely without a model. If you want texts or pictures from a model, a manager adds a connection."},
		{Q: "Which models work?", A: "Services that speak the OpenAI protocol: chat completions for texts and image generations for pictures. This includes many hosted services and programs on your own machine. A model has to be able to do what you ask, for example look at a picture."},
		{Q: "Can a model change the sheet?", A: "No. What a model writes, what stands in a file and what a web page says is stored as text or a picture and nothing else. It cannot add nodes, start requests, choose a version or give rights."},
		{Q: "How exact is the price that I see?", A: "It is the highest price, worked out from the prices you entered, the length of the task and the longest answer you allow. The real cost is usually lower and is written down from what the service reports. If a service reports nothing, the highest price counts."},
		{Q: "What happens if the server stops during a request?", A: "Nobody knows then whether the service has carried it out. The request is marked as unclear, counts in full and is never sent again by itself. A person decides."},
		{Q: "What do people outside see?", A: "On a form: its questions with the usual answers, and the results you have chosen. On a shared presentation: the pages as they were when you shared them. Both have long secret addresses that you can switch off. Whoever has the address can open it."},
		{Q: "Which files can I use?", A: "Texts, CSV tables and PNG, JPEG, GIF and WebP pictures up to 25 MB and 40 megapixels. Pictures are stored anew with at most 3,000 pixels on the longer side, without place, camera or date. GIF files keep their first picture only. SVG files are refused because they can hold programs."},
		{Q: "Can I use the canvas without a mouse?", A: "Yes. Tab goes through the nodes, Enter opens one, Alt with the arrow keys moves it. The list view shows the same sheet in words and in order, can do the same things and needs no JavaScript."},
		{Q: "Is it connected to AI-Flow?", A: "No. Pasteup is independent software for a similar need: joining AI models and other steps on a canvas. It is not made or endorsed by the authors of AI-Flow and contains none of its code."},
	},
	Plans: []platform.Plan{
		{Key: "free", Name: "Table", Blurb: "For trying things out.", Limits: map[string]int64{"sheets": 5, "parts": 3, "forms": 1, "storage": 200, "requests": 100, "fills": 50, "seats": 2}, Perks: []string{"5 sheets, 3 parts", "1 form, 50 answers a month", "100 model requests a month", "200 MB of pictures", "2 seats"}},
		{Key: "studio", Name: "Studio", Blurb: "For a team with several projects.", Price: 2900, Limits: map[string]int64{"sheets": 100, "parts": 50, "forms": 20, "storage": 10000, "requests": 5000, "fills": 2000, "seats": 12}, Perks: []string{"100 sheets, 50 parts", "20 forms, 2,000 answers a month", "5,000 model requests a month", "10 GB of pictures", "12 seats"}},
		{Key: "house", Name: "House", Blurb: "For many teams.", Price: 9900, Limits: map[string]int64{"sheets": -1, "parts": -1, "forms": -1, "storage": -1, "requests": -1, "fills": -1, "seats": -1}, Perks: []string{"Unlimited sheets and parts", "Unlimited forms and answers", "Unlimited model requests", "Unlimited storage", "Unlimited seats"}},
	},
	Nav: []platform.NavItem{
		{Href: "/app/sheets", Label: "Sheets", Icon: "layers", Min: "viewer"}, {Href: "/app/parts", Label: "Parts", Icon: "cpu", Min: "viewer"}, {Href: "/app/forms", Label: "Forms", Icon: "globe", Min: "viewer"}, {Href: "/app/shares", Label: "Presentations", Icon: "play", Min: "viewer"}, {Href: "/app/comments", Label: "Comments", Icon: "chat", Min: "viewer"}, {Href: "/app/makings", Label: "Model requests", Icon: "clock", Min: "viewer"}, {Href: "/app/money", Label: "Money", Icon: "chart", Min: "viewer"},
		{Href: "/app/colours", Label: "House colours", Icon: "file", Min: "viewer"}, {Href: "/app/words", Label: "Words to avoid", Icon: "book", Min: "viewer"}, {Href: "/app/connections", Label: "Model connections", Icon: "brain", Min: "viewer"},
	},
	Metrics: map[string]string{"requests": "model requests", "fills": "form answers"},
	About: []string{
		"Before pages were made on screens, they were pasted up. Headline, columns and photographs lay as pieces of paper on a white board with pale blue lines. The camera did not see that blue. People stood around the board, pushed things about, put two headlines next to each other and marked the better one in red.",
		"Making something with models lost this board. Results come one after another in a conversation, the good one is somewhere above, and nobody can say later which words and which photograph led to it.",
		"Pasteup brings the board back. Everything lies next to each other, a person chooses, and each piece knows what it was made from. Exact work such as cropping, calculating or counting signs is done by rules and costs nothing. Models are asked only when somebody has seen what it will cost.",
	},
	DocsIntro: "Read sheets with their results and let your own programs use a form.",
	Post: platform.Post{
		Title:   "Put two versions next to each other before you ask for a third",
		Summary: "It is easy to ask for more and hard to choose. A short routine for looking at versions with other people.",
		Body: `Making another version costs almost nothing. That is why folders fill up with final-3 and final-3-new, and why the decision still waits.

A small routine helps. First write down what the piece has to do. A poster for an evening walk has to say what, when and where to somebody who passes on a bicycle. That sentence stays next to the versions.

Then lay two versions side by side. Two, because three already invite people to mix them. Change one thing between them: the words, or the colour, or the picture. If everything is different, nobody can say afterwards why one was better.

Let everybody say which one does the job, starting with the person who has worked on it least. Then one person chooses. Mark the choice where all can see it, and leave the other version on the sheet. It is not rubbish. In two weeks somebody will ask why the headline is not longer, and there is the answer.

Only now ask whether a third version is needed. Most of the time a single row needs something else: one date is longer, one photograph is too dark for white letters. Change that row and leave the rest alone.

At the end give the state a name, such as “as shown to the printer”. When a question comes, you open exactly that state and not the one that happens to be there today.`,
	},
}
