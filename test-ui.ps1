$html = Get-Content -Raw index.html
if ($html -notmatch 'Fetch Episodes') { throw 'missing fetch control' }
if ($html -notmatch 'Select all') { throw 'missing select-all control' }
if ($html -notmatch 'Guardians of the Dafeng') { throw 'missing sample drama' }
if ($html -notmatch 'Blossom in Darkness') { throw 'missing second sample drama' }
if ($html -notmatch 'blossom-in-darkness') { throw 'missing second sample URL' }
if ($html -notmatch 'new URL') { throw 'missing domain-aware URL parsing' }
