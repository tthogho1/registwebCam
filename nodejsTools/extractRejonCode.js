

async function a(){
	const url = "https://api.windy.com/webcams/api/v3/regions?lang=en";

	const headers = {
  		"accept": "application/json",
  		"x-windy-api-key": process.env.WINDY_API_KEY,
	};

	const response = await fetch(url, {
 		method: "GET",
  		headers,
	});

	jsonArray = await response.json();
	
	console.log(jsonArray);
	const codes = jsonArray.filter((item) => item.hasOwnProperty("code")).map((item) => item.code);
	console.log(codes);
}


a();
