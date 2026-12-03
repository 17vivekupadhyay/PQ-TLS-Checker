"""Assign a type to each of the 1,000 sites in data/canada-1000-report.json.

Hand-classified by reading every domain (Tranco gives no categories). Anything
not listed below is treated as a business. Best effort: a few obscure domains
may be miscategorized, which is why counts on the chart are shown alongside
percentages.

usage: python3 -I docs/linkedin/categorize.py   (from the repo root)
writes data/canada-1000-categories.csv
"""
import csv, json, re

UNIVERSITIES = """
utoronto ubc sfu mcgill uwaterloo ualberta yorku ucalgary uvic umontreal usask uwo mcmaster queensu
uoguelph uqam dal carleton uottawa ulaval concordia umanitoba mun unb torontomu wlu usherbrooke
polymtl uwindsor brocku uregina bcit uwinnipeg tru uquebec athabascau lakeheadu uqac acadiau uleth
ontariotechu trentu viu nait hec uqtr upei humber smu unbc douglascollege rrc etsmtl senecapolytechnic
mta mtroyal georgebrown ubishops laurentian sheridancollege ufv royalroads stfx inrs macewan
bowvalleycollege brandonu twu ocadu kpu centennialcollege rmc msvu umoncton uqar sait nipissingu
fanshawec capilanou langara ecuad uqo mohawkcollege nscc niagaracollege durhamcollege canadorecollege
teluq selkirk saskpolytech cbu scholaris opentextbc bccampus ecampusontario ouac.on ubcpress mqup
citizenlab
"""
SCHOOLS = """
epsb yrdsb cbe.ab cssd.ab burnabyschools myontarioedu ednet.ns wrdsb tdsb.on ocdsb myschoolsask
mozaikportail mozaikacces portailparents
"""
GOVERNMENT = """
alberta ontario toronto weather.gc bankofcanada canadapost-postescanada olg novascotia ourcommons
vancouver nfb ccohs parl gnb bdc saskatchewan calgary ottawa gov.bc edmonton revenuquebec nrc montreal
ttc princeedwardisland clegc-gckey.gc yukon hamilton gallery idrc elections winnipeg nslegislature gg
mississauga coquitlam regionofwaterloo statcan translink electionsquebec.qc sqdc gov.mb richmond
sencanada vpl scc-csc rcmp cic.gc cityofkingston ontarioparks manitoba elections.ab
torontopubliclibrary espacepourlavie halifax nac-cna historymuseum oeb canadacouncil warmuseum educanada
albertaparks surrey noscommunes onf tps peelregion greatersudbury saskatoon nature collectionscanada
brampton bcparks bcassessment justice.gc edc ontariocourts agco tcps2core london liquormarts drivebc
calgarylibrary rtcquebec kelowna victoria trca wsib osc burlington ingenium burnaby durham
pentictonlibrary meteo.gc saskjobs markham fcc-fac citywindsor banqueducanada gov.nl kitchener nlc-bnc
westvancouver york workbc gcsurplus guelph dfo-mpo.gc oakville humanrights vaughan bclaws canadabusiness
securities-administrators viarail mint alc sedarplus jobbank.gc guichetemplois.gc
"""
HEALTH = """
albertahealthservices camh cancercareontario uhn healthlinkbc sickkids nshealth vch toh cihi
publichealthontario fraserhealth phsa sunnybrook bccdc aboutkidshealth interiorhealth islandhealth
kingstonhsc nlhealthservices connexontario ontariohealth clicsante ohri blood
"""
MEDIA = """
cbc ctvnews globalnews lapresse radio-canada sportsnet tsn bnnbloomberg torontosun citynews
huffingtonpost globalresearch tvanouvelles macleans newswire canoe rebel thetyee canadiangeographic
thewalrus rds bellmedia exclaim crave cheknews ipolitics rabble avenue iheartradio iphoneincanada
metronews 985fm thechronicleherald thecanadianpressnews singtao 7jours salutbonjour tvmedia driving
readersdigest citytvplus cmaj baytoday sasktoday stcatharinesstandard tvasports besthealthmag moneysense
urbantoronto runningmagazine cpac aptnnews niagarafallsreview brantfordexpositor pentictonherald
wellandtribune energeticcity thedeepdive obj energynow huffpost msn thevarsity universityaffairs
strategyonline fool money immigrationnewscanada theobserver carillon thehub protegez-vous clindoeil
sunwire tribute newspaceeconomy
"""
NONPROFIT = """
youradchoices python muug jvns lawlibrary redcross cancer heartandstroke cps netzeroatlantic cpacanada
native-land ncf alzheimer diabetes policyalternatives cupe biographi olympic michaelgeist liberal math
crea saskhistoryonline anglican nctr kidshelpphone energyeducation ccsa mitacs arcabc army unicef
cda-adc grassrootschinesehistory wwf bible amnesty cfib-fcei scienceworld conferenceboard
standardbredcanada rnao ottawatourism ndp unitedchurcharchives cypherpunks conservative ibc hotdocs
holstein rasc cpa caa ealdormere cnib ckc chamber iisd bcgsc letstalkscience lung ontariospca dietitians
natureconservancy royalcollege salvationarmy lutteanalphabetisme afn environmentaldefence
macdonaldlaurier usports golfcanada mediasmarts alloprof.qc inaturalist cioosatlantic copian canlii
ciro mentalhealthcommission 211 cmha innovation perimeterinstitute triumf banffcentre openparliament
borealisdata frdr birs ogsl nosorigines.qc canadiana thecanadianencyclopedia ourontario
maritimehistoryofthegreatlakes hmdb cptdb mstdn lemmy 2024tonycotesummergames lso college-ic
cma hockeycanada resist
"""

GROUPS = [
    ("Universities & colleges", UNIVERSITIES),
    ("Schools & school boards", SCHOOLS),
    ("Government & public agencies", GOVERNMENT),
    ("Hospitals & health authorities", HEALTH),
    ("News & media", MEDIA),
    ("Non-profits & associations", NONPROFIT),
]

lookup = {}
for name, words in GROUPS:
    for w in words.split():
        domain = w if re.search(r"\.(com|ca)$", w) else w + ".ca"
        if domain in lookup:
            raise SystemExit(f"{domain} listed twice ({lookup[domain]}, {name})")
        lookup[domain] = name
# Generic-TLD entries that aren't businesses.
lookup["torontosun.com"] = "News & media"
lookup["canada.com"] = "News & media"
lookup.pop("torontosun.ca", None)

report = json.load(open("data/canada-1000-report.json"))
used = set()
with open("data/canada-1000-categories.csv", "w", newline="") as f:
    w = csv.writer(f)
    w.writerow(["domain", "source_domain", "category"])
    for s in report["sites"]:
        src = re.sub(r" \(#\d+\)$", "", s["name"])
        cat = lookup.get(src, "Businesses")
        used.add(src)
        w.writerow([s["domain"], src, cat])

unused = sorted(set(lookup) - used)
if unused:
    print("listed but not in report:", unused)
counts = {}
for s in report["sites"]:
    c = lookup.get(re.sub(r" \(#\d+\)$", "", s["name"]), "Businesses")
    counts[c] = counts.get(c, 0) + 1
for c, n in sorted(counts.items(), key=lambda x: -x[1]):
    print(f"{n:4d}  {c}")
