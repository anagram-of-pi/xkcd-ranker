# xkcd Ranker

A website for voting on the best xkcd comics and crowdsourcing a ranking.

<!--TODO: Link to hosted website-->
## **[Vote here](https://xkcd-voting.anagram-of-pi.hackclub.app)!**
<!--TODO: Add demo image-->
[![...Demo Image](./demo/demo.png)](https://xkcd-voting.anagram-of-pi.hackclub.app)

Anyone can vote by choosing between two randomly chosen comics. This vote gets recorded and saved to the server where the comics get displayed on a public leaderboard.

---

> [!NOTE]
> Most of this project was made using an LLM (OpenCode Zen, Big Pickle). I know that many people will not care, but I do feel that it is important to disclose. 
> 
> I don't like to use LLMs to code projects, but I don't have time right now to make this myself and I just wanted to get it out there.
> 
> I have tried to clearly mark what was AI and what was myself. 
> Generally, I avoid any user interactions to be dictated by an LLM. The front end and README are my own.
> I came up with the idea, and I like to think that I understand most of what is going on, although for this project that mostly only extends to a high level understanding of the technology being used and the methods, not the actual code. Most decisions and all important ones were at the very least run past myself.

An in depth technical explanation of the written by the LLM as it wrote the code can be found [here](./TECHNICAL.md) if you are interested.
You will find [memory.md](./memory.md) at the root of the folder, the internal memory file that the LLM used.

The backend saves all relevant interactions (in other words, raw votes) to a SQL database so that analysis can be done retroactively, and offline.
